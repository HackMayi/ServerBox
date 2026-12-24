import { spawnSync } from "node:child_process";
import {
  copyFileSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  renameSync,
  rmSync,
  openSync,
  closeSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { randomUUID } from "node:crypto";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { isDeepStrictEqual } from "node:util";
import {
  releaseConfig,
  validateRelease,
  validateVersion,
  fileDigest,
} from "./release.mjs";

const root = fileURLToPath(new URL("../", import.meta.url));
const repository = "HackMayi/ServerBox";

function sameRelease(source, target, config, version) {
  const a = validateRelease(source, config, version);
  const b = validateRelease(target, config, version);
  if (!isDeepStrictEqual(a, b))
    throw Error(
      "Refusing to overwrite immutable version with different content",
    );
}

function preventDowngrade(destination, version) {
  const pointer = path.join(destination, "latest.json");
  if (!existsSync(pointer)) return;
  const latest = JSON.parse(readFileSync(pointer, "utf8"));
  if (
    latest.channel !== "internal" ||
    typeof latest.tag_name !== "string" ||
    !latest.tag_name.startsWith("v")
  )
    throw Error("Invalid existing internal latest.json");
  const current = latest.tag_name.slice(1);
  validateVersion(current);
  const previous = current.split(".").map(Number);
  const next = version.split(".").map(Number);
  for (let i = 0; i < previous.length; i++) {
    if (next[i] < previous[i])
      throw Error(`Refusing latest downgrade from ${current} to ${version}`);
    if (next[i] > previous[i]) return;
  }
}

export function publishInternal(
  source,
  destination,
  config,
  version,
  dryRun = false,
) {
  if (config.channel !== "internal")
    throw Error("Internal publisher requires internal channel");
  validateRelease(source, config, version);
  if (!destination || !path.isAbsolute(destination))
    throw Error(
      "SERVERBOX_INTERNAL_PUBLISH_DIR must be an absolute directory or UNC share",
    );
  const target = path.join(destination, "releases", version);
  if (existsSync(target)) sameRelease(source, target, config, version);
  if (dryRun) {
    preventDowngrade(destination, version);
    return;
  }
  mkdirSync(destination, { recursive: true });
  // A shared lock prevents competing publishers from replacing the same version or pointer.
  const lock = path.join(destination, ".serverbox-publish.lock");
  const handle = openSync(lock, "wx");
  const stage = path.join(destination, "releases", `.stage-${randomUUID()}`);
  const pointer = path.join(destination, `.latest-${randomUUID()}.json`);
  try {
    preventDowngrade(destination, version);
    mkdirSync(path.dirname(target), { recursive: true });
    if (existsSync(target)) sameRelease(source, target, config, version);
    else {
      mkdirSync(stage);
      const manifest = validateRelease(source, config, version);
      for (const name of [
        ...manifest.assets.map((asset) => asset.name),
        "release-manifest.json",
        "latest.json",
      ])
        copyFileSync(path.join(source, name), path.join(stage, name));
      sameRelease(source, stage, config, version);
      renameSync(stage, target);
    }
    copyFileSync(path.join(target, "latest.json"), pointer);
    // Rename in the same directory replaces the pointer without a missing-file window.
    renameSync(pointer, path.join(destination, "latest.json"));
  } finally {
    rmSync(stage, { recursive: true, force: true });
    rmSync(pointer, { force: true });
    closeSync(handle);
    rmSync(lock);
  }
}

function gh(args, options = {}) {
  const result = spawnSync("gh", args, { encoding: "utf8", ...options });
  if (result.error) throw result.error;
  if (result.status !== 0)
    throw Error(`gh failed: ${result.stderr || result.stdout}`);
  return result.stdout;
}

export function publishGithub(
  source,
  config,
  version,
  dryRun = false,
  run = gh,
) {
  if (config.channel !== "github")
    throw Error("GitHub publisher requires github channel");
  const manifest = validateRelease(source, config, version);
  if (dryRun) return;
  const tag = `v${version}`;
  // Listing must succeed: an auth/network failure must never be interpreted as a missing release.
  const releases = JSON.parse(
    run(["api", `repos/${repository}/releases`, "--paginate", "--slurp"]),
  ).flat();
  const existing = releases.find((release) => release.tag_name === tag);
  if (existing) {
    const expected = [
      ...manifest.assets.map((asset) => asset.name),
      "release-manifest.json",
    ];
    const present = existing.assets.map((asset) => asset.name);
    if (
      new Set(present).size !== present.length ||
      present.some((name) => !expected.includes(name)) ||
      (!existing.draft && present.length !== expected.length)
    )
      throw Error(
        "Existing GitHub release assets differ; immutable version cannot be overwritten",
      );
    const temp = mkdtempSync(path.join(tmpdir(), "serverbox-verify-"));
    try {
      if (present.length) {
        run(["release", "download", tag, "--repo", repository, "--dir", temp]);
        for (const name of present) {
          if (
            !isDeepStrictEqual(
              fileDigest(path.join(source, name)),
              fileDigest(path.join(temp, name)),
            )
          )
            throw Error(
              `Existing GitHub asset hash/size mismatch: ${name}; immutable version cannot be overwritten`,
            );
        }
      }
      if (present.length === expected.length)
        sameRelease(source, temp, config, version);
    } finally {
      rmSync(temp, { recursive: true, force: true });
    }
    const missing = expected.filter((name) => !present.includes(name));
    if (missing.length) {
      validateRelease(source, config, version);
      run([
        "release",
        "upload",
        tag,
        "--repo",
        repository,
        ...missing.map((name) => path.join(source, name)),
      ]);
    }
    if (existing.draft)
      run(["release", "edit", tag, "--repo", repository, "--draft=false"]);
    return;
  }
  validateRelease(source, config, version);
  run([
    "release",
    "create",
    tag,
    "--repo",
    repository,
    "--verify-tag",
    "--draft",
    "--title",
    `ServerBox ${tag}`,
    "--generate-notes",
  ]);
  validateRelease(source, config, version);
  run([
    "release",
    "upload",
    tag,
    "--repo",
    repository,
    ...manifest.assets.map((asset) => path.join(source, asset.name)),
    path.join(source, "release-manifest.json"),
  ]);
  run(["release", "edit", tag, "--repo", repository, "--draft=false"]);
}

export function main(args = process.argv.slice(2), env = process.env) {
  if (args.some((arg) => arg !== "--dry-run" && !arg.startsWith("--channel=")))
    throw Error("Unknown publish argument");
  const config = releaseConfig(args, env);
  const version = JSON.parse(
    readFileSync(path.join(root, "package.json"), "utf8"),
  ).version;
  validateVersion(version);
  const source = path.join(root, "bin", config.channel, version);
  const dryRun = args.includes("--dry-run");
  if (config.channel === "internal")
    publishInternal(
      source,
      env.SERVERBOX_INTERNAL_PUBLISH_DIR,
      config,
      version,
      dryRun,
    );
  else publishGithub(source, config, version, dryRun);
  console.log(
    `${dryRun ? "Validated" : "Published"}: ${config.channel} ${version}`,
  );
}

if (
  process.argv[1] &&
  path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)
) {
  try {
    main();
  } catch (error) {
    console.error(error.message);
    process.exitCode = 1;
  }
}
