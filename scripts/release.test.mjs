import test from "node:test";
import assert from "node:assert/strict";
import {
  mkdtempSync,
  mkdirSync,
  writeFileSync,
  readFileSync,
  existsSync,
  rmSync,
  copyFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import {
  releaseConfig,
  assetNames,
  fileDigest,
  writeReleaseMetadata,
  validateRelease,
  validateVersion,
} from "./release.mjs";
import { publishInternal, publishGithub } from "./publish.mjs";

const version = "1.9.2";
const internal = {
  channel: "internal",
  updateURL: "https://updates.example:8443/serverbox/latest.json",
};
const github = { channel: "github", updateURL: "" };
function fixture(t, config = internal, releaseVersion = version) {
  const root = mkdtempSync(path.join(tmpdir(), "serverbox-release-test-"));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  const source = path.join(root, "source");
  mkdirSync(source);
  for (const name of assetNames(releaseVersion)) {
    if (name.endsWith(".sha256")) {
      const binary = name.slice(0, -7);
      writeFileSync(
        path.join(source, name),
        `${fileDigest(path.join(source, binary)).sha256}  ${binary}\n`,
      );
    } else writeFileSync(path.join(source, name), `fixture ${name}`);
  }
  writeReleaseMetadata(source, config, releaseVersion);
  return { root, source, destination: path.join(root, "share") };
}

test("versions match Go numeric components without leading zeros and at most nine digits", () => {
  for (const value of ["0.0.0", "1.9.2", "999999999.0.123456789"])
    assert.doesNotThrow(() => validateVersion(value));
  for (const value of [
    "01.2.3",
    "1.02.3",
    "1.2.03",
    "00.0.0",
    "1000000000.0.0",
    "0.1000000000.0",
    "0.0.1000000000",
    "v1.2.3",
    "1.2.3-beta",
    "1.2.3\n",
    123,
    null,
  ])
    assert.throws(() => validateVersion(value), /Invalid release version/);
});

test("internal publishing rejects numeric downgrades under lock and leaves pointer and versions intact", (t) => {
  const { source, destination } = fixture(t);
  mkdirSync(destination);
  const pointer = path.join(destination, "latest.json");
  for (const current of ["1.9.3", "1.10.0", "2.0.0"]) {
    const content = JSON.stringify({
      channel: "internal",
      tag_name: `v${current}`,
    });
    writeFileSync(pointer, content);
    for (const dryRun of [true, false]) {
      assert.throws(
        () => publishInternal(source, destination, internal, version, dryRun),
        /latest downgrade/,
      );
      assert.equal(readFileSync(pointer, "utf8"), content);
      assert.equal(
        existsSync(path.join(destination, "releases", version)),
        false,
      );
      assert.equal(
        existsSync(path.join(destination, ".serverbox-publish.lock")),
        false,
      );
    }
  }
  writeFileSync(
    pointer,
    JSON.stringify({ channel: "internal", tag_name: "v1.8.999999999" }),
  );
  publishInternal(source, destination, internal, version);
  assert.equal(JSON.parse(readFileSync(pointer)).tag_name, `v${version}`);
  // A retry of an older, already present immutable version must not roll back latest either.
  writeFileSync(
    pointer,
    JSON.stringify({ channel: "internal", tag_name: "v1.10.0" }),
  );
  assert.throws(
    () => publishInternal(source, destination, internal, version),
    /latest downgrade/,
  );
});

test("malformed existing internal latest fails closed and releases the lock", (t) => {
  const { source, destination } = fixture(t);
  mkdirSync(destination);
  for (const latest of [
    { channel: "github", tag_name: "v2.0.0" },
    { channel: "internal", tag_name: "v01.0.0" },
    { channel: "internal" },
  ]) {
    writeFileSync(
      path.join(destination, "latest.json"),
      JSON.stringify(latest),
    );
    assert.throws(
      () => publishInternal(source, destination, internal, version),
      /Invalid/,
    );
    assert.equal(
      existsSync(path.join(destination, ".serverbox-publish.lock")),
      false,
    );
  }
});

test("channel defaults, strict selection and HTTPS URL with custom port", () => {
  assert.deepEqual(
    releaseConfig([], { SERVERBOX_INTERNAL_UPDATE_URL: internal.updateURL }),
    github,
  );
  assert.deepEqual(
    releaseConfig(["--channel=internal"], {
      SERVERBOX_INTERNAL_UPDATE_URL: internal.updateURL,
    }),
    internal,
  );
  for (const args of [
    ["--channel=other"],
    ["--channel=github", "--channel=internal"],
  ])
    assert.throws(() => releaseConfig(args), /channel/i);
  for (const url of [
    undefined,
    "http://host/latest.json",
    "https://host/a.json",
    "https://host:8443/latest.json?q=x",
    "https://user@host/latest.json",
    "https://host/a/../latest.json",
    "https://host/%61/latest.json",
    "https://host/latest.json#x",
    "https://host/a b/latest.json",
  ])
    assert.throws(
      () =>
        releaseConfig(["--channel=internal"], {
          SERVERBOX_INTERNAL_UPDATE_URL: url,
        }),
      /URL/,
    );
});

test("publishers reject the other channel before any side effects", (t) => {
  const { source, destination } = fixture(t);
  assert.throws(
    () =>
      publishGithub(source, internal, version, false, () =>
        assert.fail("gh must not run"),
      ),
    /requires github/,
  );
  assert.throws(
    () => publishInternal(source, destination, github, version),
    /requires internal/,
  );
  assert.equal(existsSync(destination), false);
});

test("internal lock blocks competing publishers without changing latest", (t) => {
  const { source, destination } = fixture(t);
  mkdirSync(destination);
  writeFileSync(path.join(destination, ".serverbox-publish.lock"), "locked");
  writeFileSync(path.join(destination, "latest.json"), "previous");
  assert.throws(
    () => publishInternal(source, destination, internal, version),
    /EEXIST/,
  );
  assert.equal(
    readFileSync(path.join(destination, "latest.json"), "utf8"),
    "previous",
  );
});

test("metadata has four assets, compatible latest schema and channel-specific URLs", (t) => {
  const { source } = fixture(t);
  const manifest = validateRelease(source, internal, version);
  const latest = JSON.parse(readFileSync(path.join(source, "latest.json")));
  assert.equal(manifest.assets.length, 4);
  assert.equal(latest.channel, "internal");
  assert.equal(latest.tag_name, `v${version}`);
  assert.equal(latest.draft, false);
  assert.equal(latest.prerelease, false);
  for (const asset of latest.assets)
    assert.equal(
      asset.browser_download_url,
      `https://updates.example:8443/serverbox/releases/${version}/${asset.name}`,
    );
  assert.throws(() => validateRelease(source, github, version), /mismatch/);
  assert.throws(() => validateRelease(source, internal, "2.0.0"), /mismatch/);
  assert.throws(
    () =>
      validateRelease(
        source,
        { ...internal, updateURL: "https://other/latest.json" },
        version,
      ),
    /mismatch/,
  );
});

test("every asset including checksum files is hash-validated", (t) => {
  for (const name of assetNames(version)) {
    const { source } = fixture(t);
    writeFileSync(path.join(source, name), "tampered");
    assert.throws(
      () => validateRelease(source, internal, version),
      /hash\/size mismatch/,
    );
  }
});

test("rejects incomplete manifests and forged checksum/latest content", (t) => {
  const { source } = fixture(t);
  const manifestPath = path.join(source, "release-manifest.json");
  const manifest = JSON.parse(readFileSync(manifestPath));
  writeFileSync(
    manifestPath,
    JSON.stringify({ ...manifest, assets: manifest.assets.slice(1) }),
  );
  assert.throws(() => validateRelease(source, internal, version), /four/);
  writeFileSync(manifestPath, JSON.stringify(manifest));
  writeFileSync(
    path.join(source, "latest.json"),
    JSON.stringify({ channel: "github" }),
  );
  assert.throws(
    () => validateRelease(source, internal, version),
    /latest.json/,
  );
  const checksum = path.join(source, assetNames(version)[1]);
  writeFileSync(checksum, "forged checksum");
  writeReleaseMetadata(source, internal, version);
  assert.throws(
    () => validateRelease(source, internal, version),
    /Checksum file/,
  );
});

test("internal dry-run writes nothing; publish verifies copies and permits identical retries", (t) => {
  const { source, destination } = fixture(t);
  publishInternal(source, destination, internal, version, true);
  assert.equal(existsSync(destination), false);
  publishInternal(source, destination, internal, version);
  const target = path.join(destination, "releases", version);
  validateRelease(target, internal, version);
  assert.equal(
    readFileSync(path.join(destination, "latest.json"), "utf8"),
    readFileSync(path.join(source, "latest.json"), "utf8"),
  );
  publishInternal(source, destination, internal, version);
  assert.equal(
    existsSync(path.join(destination, ".serverbox-publish.lock")),
    false,
  );
});

test("immutable internal versions reject changed content even on dry-run, preserving pointer", (t) => {
  const { source, destination } = fixture(t);
  publishInternal(source, destination, internal, version);
  const pointer = readFileSync(path.join(destination, "latest.json"), "utf8");
  const name = assetNames(version)[0];
  writeFileSync(path.join(source, name), "new binary");
  writeFileSync(
    path.join(source, name + ".sha256"),
    `${fileDigest(path.join(source, name)).sha256}  ${name}\n`,
  );
  writeReleaseMetadata(source, internal, version);
  for (const dryRun of [true, false])
    assert.throws(
      () => publishInternal(source, destination, internal, version, dryRun),
      /immutable/,
    );
  assert.equal(
    readFileSync(path.join(destination, "latest.json"), "utf8"),
    pointer,
  );
});

test("GitHub dry-run is purely local and still rejects damaged assets", (t) => {
  const { source } = fixture(t, github);
  const calls = [];
  const run = (args) => {
    calls.push(args);
    return "[[]]";
  };
  publishGithub(source, github, version, true, run);
  assert.deepEqual(calls, []);
  writeFileSync(path.join(source, assetNames(version)[0]), "bad");
  assert.throws(
    () => publishGithub(source, github, version, true, run),
    /hash\/size/,
  );
  assert.equal(calls.length, 0);
});

test("GitHub creates draft, uploads four verified assets plus manifest, then publishes", (t) => {
  const { source } = fixture(t, github);
  const calls = [];
  publishGithub(source, github, version, false, (args) => {
    calls.push(args);
    return "[[]]";
  });
  assert.deepEqual(
    calls.slice(1).map((args) => args.slice(0, 2)),
    [
      ["release", "create"],
      ["release", "upload"],
      ["release", "edit"],
    ],
  );
  for (const args of calls.slice(1))
    assert.equal(args[args.indexOf("--repo") + 1], "HackMayi/ServerBox");
  assert.ok(calls[1].includes("--draft"));
  assert.equal(calls[2].length, 10);
  assert.ok(calls[3].includes("--draft=false"));
});

test("failed GitHub upload resumes only missing matching draft assets on retry", (t) => {
  for (const partial of [false, true]) {
    const { source } = fixture(t, github);
    const names = [...assetNames(version), "release-manifest.json"];
    let release;
    let failed = false;
    let published = false;
    const uploads = [];
    const run = (args) => {
      if (args[0] === "api") return JSON.stringify([release ? [release] : []]);
      assert.equal(args[args.indexOf("--repo") + 1], "HackMayi/ServerBox");
      if (args[1] === "create") {
        assert.equal(release, undefined);
        release = { tag_name: `v${version}`, draft: true, assets: [] };
      } else if (args[1] === "upload") {
        const files = args.slice(5).map((file) => path.basename(file));
        uploads.push(files);
        if (!failed) {
          failed = true;
          if (partial) release.assets.push({ name: files[0] });
          throw Error("simulated upload interruption");
        }
        for (const name of files) release.assets.push({ name });
      } else if (args[1] === "download") {
        const dir = args[args.indexOf("--dir") + 1];
        for (const { name } of release.assets)
          copyFileSync(path.join(source, name), path.join(dir, name));
      } else if (args[1] === "edit") {
        assert.deepEqual(
          release.assets.map(({ name }) => name).sort(),
          [...names].sort(),
        );
        published = true;
      } else assert.fail(`Unexpected command ${args}`);
      return "";
    };
    assert.throws(
      () => publishGithub(source, github, version, false, run),
      /interruption/,
    );
    assert.equal(published, false);
    publishGithub(source, github, version, false, run);
    assert.equal(published, true);
    assert.deepEqual(uploads[1], partial ? names.slice(1) : names);
  }
});

test("partial drafts reject conflicting or unexpected assets without upload or publication", (t) => {
  const { source } = fixture(t, github);
  for (const name of [assetNames(version)[0], "unexpected.exe"]) {
    const run = (args) => {
      if (args[0] === "api")
        return JSON.stringify([
          [{ tag_name: `v${version}`, draft: true, assets: [{ name }] }],
        ]);
      assert.equal(args[1], "download");
      const dir = args[args.indexOf("--dir") + 1];
      writeFileSync(path.join(dir, name), "different bytes");
      return "";
    };
    assert.throws(
      () => publishGithub(source, github, version, false, run),
      /immutable/,
    );
  }
});

test("existing GitHub releases require identical downloaded manifest and all asset hashes", (t) => {
  const { source } = fixture(t, github);
  const names = [...assetNames(version), "release-manifest.json"];
  let corrupt = false;
  const run = (args) => {
    if (args[0] === "api")
      return JSON.stringify([
        [{ tag_name: `v${version}`, assets: names.map((name) => ({ name })) }],
      ]);
    assert.equal(args[1], "download");
    const dir = args[args.indexOf("--dir") + 1];
    for (const name of names)
      copyFileSync(path.join(source, name), path.join(dir, name));
    if (corrupt) writeFileSync(path.join(dir, names[0]), "corrupt");
    return "";
  };
  publishGithub(source, github, version, false, run);
  corrupt = true;
  assert.throws(
    () => publishGithub(source, github, version, false, run),
    /hash\/size/,
  );
});
