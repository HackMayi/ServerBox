import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { buildInstaller } from "./installer.mjs";

test("installer refuses invalid versions before invoking a compiler", () => {
  assert.throws(
    () => buildInstaller("../bad", "missing.exe"),
    /Invalid installer version|requires Windows/,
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
  assert.match(source, /PrivilegesRequired=lowest/);
  assert.match(source, /DefaultDirName=\{localappdata\}/);
  assert.match(source, /\{userprograms\}/);
  assert.doesNotMatch(source, /\[UninstallDelete\]|\[InstallDelete\]/);
  assert.match(source, /CloseApplications=no/);
});
test("release workflow requests installer and uploads exact current-version artifacts", () => {
  const source = readFileSync(
    new URL("../.github/workflows/release.yml", import.meta.url),
    "utf8",
  );
  assert.match(source, /choco install innosetup/);
  assert.match(source, /build\.mjs --release --installer/);
  assert.match(source, /\$prefix-setup\.exe/);
  assert.doesNotMatch(source, /Get-ChildItem bin/);
});
