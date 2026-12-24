import { spawnSync } from "node:child_process";
import { readdirSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
const root = fileURLToPath(new URL("../", import.meta.url));
function collect(dir) {
  return readdirSync(dir, { withFileTypes: true }).flatMap((e) =>
    e.isDirectory()
      ? collect(path.join(dir, e.name))
      : /\.test\.(?:js|mjs|ts)$/.test(e.name)
        ? [path.join(dir, e.name)]
        : [],
  );
}
const tests = collect(path.join(root, "frontend", "src"));
if (!tests.length) throw Error("No frontend tests discovered");
const r = spawnSync(process.execPath, ["--test", ...tests], {
  stdio: "inherit",
  cwd: root,
});
if (r.error) throw r.error;
process.exit(r.status ?? 1);
