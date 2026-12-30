import { spawnSync } from "node:child_process";
import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { createHash } from "node:crypto";
import { fileURLToPath } from "node:url";
import path from "node:path";
import { buildInstaller } from "./installer.mjs";
import {
  releaseConfig,
  writeReleaseMetadata,
  validateVersion,
} from "./release.mjs";
const args = process.argv.slice(2);
if (
  args.some(
    (arg) =>
      !["--release", "--installer"].includes(arg) &&
      !arg.startsWith("--channel="),
  )
)
  throw Error("Unknown build argument");
const config = releaseConfig(args);
const root = fileURLToPath(new URL("../", import.meta.url));
process.chdir(root);
const version = JSON.parse(readFileSync("package.json", "utf8")).version;
validateVersion(version);
const release = process.argv.includes("--release");
const installer = process.argv.includes("--installer");
if (process.platform !== "win32")
  throw Error(
    "Windows desktop builds require Windows. CI builds on windows-latest.",
  );
const bin = path.join(root, "bin", config.channel, version);
mkdirSync(bin, { recursive: true });
const exe = path.join(bin, `ServerBox-${version}.exe`);
function run(cmd, args) {
  const r = spawnSync(cmd, args, {
    stdio: "inherit",
    cwd: root,
    env: { ...process.env, GOARCH: "amd64", GOOS: "windows" },
  });
  if (r.error) throw r.error;
  if (r.status !== 0) process.exit(r.status ?? 1);
}
run("python", ["scripts/make_icon.py"]);
run(process.execPath, ["node_modules/vite/bin/vite.js", "build"]);
run("go", [
  "build",
  "-trimpath",
  "-tags",
  "desktop,production",
  `-ldflags=-s -w -H=windowsgui -X serverbox/internal/application.ProductVersion=${version} -X serverbox/internal/application.ProductChannel=${config.channel} -X serverbox/internal/application.ProductUpdateURL=${config.updateURL}`,
  "-o",
  exe,
  ".",
]);
for (const arch of ["amd64", "arm64"]) {
  const gateway = path.join(bin, `serverbox-gateway-linux-${arch}`);
  const built = spawnSync(
    "go",
    ["build", "-trimpath", "-o", gateway, "./cmd/gateway"],
    {
      stdio: "inherit",
      cwd: root,
      env: { ...process.env, GOOS: "linux", GOARCH: arch, CGO_ENABLED: "0" },
    },
  );
  if (built.error) throw built.error;
  if (built.status !== 0) process.exit(built.status ?? 1);
}
const setup = installer ? buildInstaller(version, exe) : null;
if (setup) {
  const hash = createHash("sha256").update(readFileSync(setup)).digest("hex");
  writeFileSync(setup + ".sha256", `${hash}  ${path.basename(setup)}\n`);
}
if (release) {
  const zip = path.join(bin, `ServerBox-v${version}-windows-x64.zip`);
  const quote = (s) => "'" + s.replaceAll("'", "''") + "'";
  const copySetup = setup
    ? `Copy-Item -LiteralPath ${quote(setup)} -Destination (Join-Path $stage 'ServerBox-setup.exe');`
    : "";
  const copyGateway = ["amd64", "arm64"]
    .map(
      (arch) =>
        `Copy-Item -LiteralPath ${quote(path.join(bin, `serverbox-gateway-linux-${arch}`))} -Destination (Join-Path $stage 'serverbox-gateway-linux-${arch}');`,
    )
    .join(" ");
  run("powershell.exe", [
    "-NoProfile",
    "-Command",
    `$ErrorActionPreference='Stop'; $stage=Join-Path ([IO.Path]::GetTempPath()) ('ServerBox-package-'+[guid]::NewGuid()); New-Item -ItemType Directory -Path $stage | Out-Null; try {Copy-Item -LiteralPath ${quote(exe)} -Destination (Join-Path $stage 'ServerBox.exe'); ${copySetup} ${copyGateway} Compress-Archive -Path (Join-Path $stage '*') -DestinationPath ${quote(zip)} -Force} finally {Remove-Item -LiteralPath $stage -Recurse -Force}`,
  ]);
  const hash = createHash("sha256").update(readFileSync(zip)).digest("hex");
  writeFileSync(zip + ".sha256", `${hash}  ${path.basename(zip)}\n`);
  if (setup) writeReleaseMetadata(bin, config, version);
  console.log(`Release: ${zip}\nSHA256: ${hash}`);
} else console.log(`Build: ${exe}`);
