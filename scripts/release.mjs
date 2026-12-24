import { createHash } from "node:crypto";
import { readFileSync, writeFileSync, lstatSync } from "node:fs";
import path from "node:path";
import { isDeepStrictEqual } from "node:util";

export function releaseConfig(args, env = process.env) {
  const channels = args.filter((arg) => arg.startsWith("--channel="));
  if (channels.length > 1) throw Error("Specify exactly one channel");
  const channel = channels[0]?.slice("--channel=".length) ?? "github";
  if (!["github", "internal"].includes(channel)) throw Error("Invalid channel");
  const updateURL =
    channel === "internal" ? env.SERVERBOX_INTERNAL_UPDATE_URL : "";
  if (channel === "internal") validateUpdateURL(updateURL);
  return { channel, updateURL };
}

export function validateVersion(version) {
  if (
    typeof version !== "string" ||
    !/^(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})(?![\s\S])/.test(
      version,
    )
  )
    throw Error("Invalid release version");
}

export function validateUpdateURL(value) {
  let url;
  try {
    url = new URL(value);
  } catch {
    throw Error("Internal update URL must be HTTPS latest.json");
  }
  if (
    url.protocol !== "https:" ||
    !url.hostname ||
    url.username ||
    url["pass" + "word"] ||
    url.search ||
    url.hash ||
    !url.pathname.endsWith("/latest.json") ||
    /[\\\s'"%?#]/.test(value) ||
    url.href !== value ||
    value.split("/").some((segment) => segment === "." || segment === "..")
  )
    throw Error(
      "Internal update URL must be canonical HTTPS latest.json without credentials, query or fragment",
    );
}

export function assetNames(version) {
  validateVersion(version);
  const prefix = `ServerBox-v${version}-windows-x64`;
  return [
    `${prefix}.zip`,
    `${prefix}.zip.sha256`,
    `${prefix}-setup.exe`,
    `${prefix}-setup.exe.sha256`,
  ];
}

export function fileDigest(file) {
  if (!lstatSync(file).isFile())
    throw Error(`Not a regular release file: ${file}`);
  const data = readFileSync(file);
  return {
    size: data.length,
    sha256: createHash("sha256").update(data).digest("hex"),
  };
}

export function latestDocument(manifest) {
  return {
    channel: "internal",
    tag_name: `v${manifest.version}`,
    draft: false,
    prerelease: false,
    assets: manifest.assets.map(({ name, size }) => ({
      name,
      browser_download_url: `${manifest.updateURL.slice(0, -"latest.json".length)}releases/${manifest.version}/${name}`,
      size,
    })),
  };
}

export function writeReleaseMetadata(dir, config, version) {
  const manifest = {
    ...config,
    version,
    assets: assetNames(version).map((name) => ({
      name,
      ...fileDigest(path.join(dir, name)),
    })),
  };
  writeFileSync(
    path.join(dir, "release-manifest.json"),
    JSON.stringify(manifest, null, 2) + "\n",
  );
  if (config.channel === "internal")
    writeFileSync(
      path.join(dir, "latest.json"),
      JSON.stringify(latestDocument(manifest), null, 2) + "\n",
    );
  return manifest;
}

export function validateRelease(dir, config, version) {
  if (!["github", "internal"].includes(config.channel))
    throw Error("Invalid channel");
  if (config.channel === "internal") validateUpdateURL(config.updateURL);
  else if (config.updateURL !== "")
    throw Error("GitHub updateURL must be empty");
  const manifest = JSON.parse(
    readFileSync(path.join(dir, "release-manifest.json"), "utf8"),
  );
  if (
    manifest.channel !== config.channel ||
    manifest.version !== version ||
    manifest.updateURL !== config.updateURL
  )
    throw Error("Release manifest channel/version/updateURL mismatch");
  const names = assetNames(version);
  if (
    !Array.isArray(manifest.assets) ||
    manifest.assets.length !== names.length
  )
    throw Error("Manifest must contain exactly four release assets");
  for (const [index, name] of names.entries()) {
    const asset = manifest.assets[index];
    if (
      asset.name !== name ||
      !Number.isSafeInteger(asset.size) ||
      asset.size <= 0 ||
      !/^[a-f0-9]{64}$/.test(asset.sha256)
    )
      throw Error("Invalid manifest asset");
    const actual = fileDigest(path.join(dir, name));
    if (actual.size !== asset.size || actual.sha256 !== asset.sha256)
      throw Error(`Release asset hash/size mismatch: ${name}`);
    if (name.endsWith(".sha256")) {
      const binary = manifest.assets[index - 1];
      if (
        readFileSync(path.join(dir, name), "utf8") !==
        `${binary.sha256}  ${binary.name}\n`
      )
        throw Error(`Checksum file mismatch: ${name}`);
    }
  }
  if (
    config.channel === "internal" &&
    !isDeepStrictEqual(
      JSON.parse(readFileSync(path.join(dir, "latest.json"), "utf8")),
      latestDocument(manifest),
    )
  )
    throw Error(
      "Internal latest.json does not match compiled updateURL/manifest",
    );
  return manifest;
}
