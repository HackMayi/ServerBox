import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { buildInstaller } from "./installer.mjs";

test("installer refuses invalid versions before invoking a compiler", () => {
  assert.throws(
    () => buildInstaller("../bad", "missing.exe"),
    /Invalid release version|requires Windows/,
  );
});
test("missing ISCC reports an actionable error without running an installer", () => {
  if (process.platform !== "win32") return;
  const previous = process.env.ISCC_PATH;
  process.env.ISCC_PATH = "C:\\serverbox-test-missing-compiler\\iscc.exe";
  try {
    assert.throws(
      () => buildInstaller("1.8.0", "missing.exe"),
      /ISCC not found/,
    );
  } finally {
    if (previous === undefined) delete process.env.ISCC_PATH;
    else process.env.ISCC_PATH = previous;
  }
});
test("installer is per-user and preserves profile data", () => {
  const source = readFileSync(
    new URL("./installer.iss", import.meta.url),
    "utf8",
  );
  assert.ok(source.includes("AppId={{314773F3-41B1-42ED-96BF-C5841D8A1840}"));
  assert.ok(
    source.includes("DefaultDirName={localappdata}\\Programs\\ServerBox"),
  );
  assert.match(source, /PrivilegesRequired=lowest/);
  assert.match(source, /DefaultDirName=\{localappdata\}/);
  assert.match(source, /\{userprograms\}/);
  assert.doesNotMatch(source, /\[UninstallDelete\]|\[InstallDelete\]/);
  assert.match(source, /CloseApplications=no/);
  assert.match(source, /PrepareToInstall/);
  assert.match(source, /RenameFile\(Exe, Old\)/);
  assert.match(source, /DeinitializeSetup/);
  assert.match(source, /ProductGatewayAmd64/);
  assert.match(source, /ProductGatewayArm64/);
});
test("release zip stays compatible with the two-file updater", () => {
  const source = readFileSync(new URL("./build.mjs", import.meta.url), "utf8");
  assert.match(source, /ServerBox\.exe/);
  assert.match(source, /ServerBox-setup\.exe/);
  assert.doesNotMatch(
    source,
    /Destination \(Join-Path \$stage 'serverbox-gateway-linux-/,
  );
});
test("release workflow requests installer and uploads exact current-version artifacts", () => {
  const source = readFileSync(
    new URL("../.github/workflows/release.yml", import.meta.url),
    "utf8",
  );
  assert.match(source, /choco install innosetup/);
  assert.match(source, /build\.mjs --release --installer/);
  assert.match(source, /build\.mjs --release --installer --channel=github/);
  assert.match(source, /npm run publish:github/);
  assert.match(source, /npm run test:scripts/);
  assert.doesNotMatch(source, /Get-ChildItem bin/);
});
