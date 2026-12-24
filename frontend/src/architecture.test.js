import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync, readdirSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
const root = fileURLToPath(new URL("./", import.meta.url));
function files(dir) {
  return readdirSync(dir, { withFileTypes: true }).flatMap((e) =>
    e.isDirectory() ? files(path.join(dir, e.name)) : [path.join(dir, e.name)],
  );
}
test("Wails 桥接仅由 API 适配层访问，业务模块保持独立", () => {
  const offenders = files(root)
    .filter(
      (f) =>
        /\.(vue|js|ts)$/.test(f) &&
        !f.includes(`${path.sep}bridge${path.sep}`) &&
        !f.includes(".test."),
    )
    .filter((f) =>
      /window\.go|globalThis\.window\.go/.test(readFileSync(f, "utf8")),
    );
  assert.deepEqual(offenders, []);
});
test("应用根组件只组装模块，不再管理认证和SSH协议", () => {
  const text = readFileSync(path.join(root, "app/App.vue"), "utf8");
  assert.ok(text.split("\n").length < 300);
  assert.doesNotMatch(
    text,
    /api\.(?:Open|Connect|ProtectKey)|function\s+(?:submit|testServer)/,
  );
});
