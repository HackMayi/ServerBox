import { spawnSync } from "node:child_process";
import { existsSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import path from "node:path";
import { validateVersion } from "./release.mjs";
const root = fileURLToPath(new URL("../", import.meta.url));
export function buildInstaller(version, exe) {
  if (process.platform !== "win32") throw Error("Inno Setup requires Windows");
  validateVersion(version);
  const candidates = [
    process.env.ISCC_PATH,
    "C:\\Program Files (x86)\\Inno Setup 7\\ISCC.exe",
    "C:\\Program Files\\Inno Setup 7\\ISCC.exe",
    "C:\\Program Files (x86)\\Inno Setup 6\\ISCC.exe",
    "C:\\Program Files\\Inno Setup 6\\ISCC.exe",
  ].filter(Boolean);
  const compiler =
    process.env.ISCC_PATH || candidates.find(existsSync) || "iscc.exe";
  const probe = spawnSync(compiler, ["/?"], { stdio: "ignore" });
  if (probe.error)
    throw Error(
      "ISCC not found. Install Inno Setup 6/7 or set ISCC_PATH. No installer was run.",
    );
  const dir = path.dirname(path.resolve(exe));
  const gatewayAmd64 = path.join(dir, "serverbox-gateway-linux-amd64");
  const gatewayArm64 = path.join(dir, "serverbox-gateway-linux-arm64");
  if (!existsSync(gatewayAmd64) || !existsSync(gatewayArm64))
    throw Error(
      "Gateway binaries missing next to the desktop executable. No installer was run.",
    );
  const result = spawnSync(
    compiler,
    [
      `/DProductVersion=${version}`,
      `/DProductExe=${exe}`,
      `/DProductGatewayAmd64=${gatewayAmd64}`,
      `/DProductGatewayArm64=${gatewayArm64}`,
      `/DOutputDir=${dir}`,
      path.join(root, "scripts", "installer.iss"),
    ],
    { stdio: "inherit" },
  );
  if (result.error) throw result.error;
  if (result.status !== 0) throw Error(`ISCC failed: ${result.status}`);
  const setup = path.join(
    path.dirname(path.resolve(exe)),
    `ServerBox-v${version}-windows-x64-setup.exe`,
  );
  if (
    !existsSync(setup) ||
    readFileSync(setup).subarray(0, 2).toString() !== "MZ"
  )
    throw Error("Installer output missing or invalid");
  return setup;
}
