import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync, readdirSync, existsSync } from "node:fs";
import { fileURLToPath } from "node:url";
import path from "node:path";
import {
  parse,
  compileScript,
  compileTemplate,
  compileStyle,
} from "vue/compiler-sfc";
const root = fileURLToPath(new URL("../", import.meta.url));
test("所有前端组件脚本、模板、样式及相对模块路径有效", () => {
  for (const file of readdirSync(root, { recursive: true }).filter((file) =>
    /\.(vue|js|ts)$/.test(file),
  )) {
    const filename = path.join(root, file);
    const source = readFileSync(filename, "utf8");
    if (!file.endsWith(".test.js")) {
      assert.doesNotMatch(source, /window\.go/, file);
      for (const match of source.matchAll(
        /(?:from\s*|import\s*\(|src=)["'](\.[^"']+)["']/g,
      ))
        assert.ok(
          existsSync(
            path.resolve(path.dirname(filename), match[1].split("?")[0]),
          ),
          `${file}: ${match[1]}`,
        );
    }
    if (!file.endsWith(".vue")) continue;
    const { descriptor, errors } = parse(source, { filename });
    assert.deepEqual(errors, [], file);
    const script = compileScript(descriptor, { id: file });
    assert.deepEqual(
      compileTemplate({
        source: descriptor.template.content,
        filename,
        id: file,
        compilerOptions: { bindingMetadata: script.bindings },
      }).errors,
      [],
      file,
    );
    for (const style of descriptor.styles)
      assert.deepEqual(
        compileStyle({
          source: style.src
            ? readFileSync(
                path.resolve(path.dirname(filename), style.src),
                "utf8",
              )
            : style.content,
          filename,
          id: file,
          scoped: style.scoped,
        }).errors,
        [],
        file,
      );
  }
  assert.ok(
    readFileSync(path.join(root, "app/App.vue"), "utf8").split("\n").length <
      1000,
  );
});
