import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import {
  parse,
  compileScript,
  compileTemplate,
  compileStyle,
} from "vue/compiler-sfc";

test("团队网关页面可编译", () => {
  const filename = "Team.vue",
    id = "data-v-team";
  const { descriptor, errors } = parse(
    readFileSync(new URL(filename, import.meta.url), "utf8"),
    { filename },
  );
  assert.deepEqual(errors, []);
  const script = compileScript(descriptor, { id });
  const template = compileTemplate({
    filename,
    id,
    source: descriptor.template.content,
    compilerOptions: { bindingMetadata: script.bindings },
  });
  assert.deepEqual(template.errors, []);
  for (const style of descriptor.styles) {
    assert.equal(style.scoped, true);
    assert.deepEqual(
      compileStyle({ filename, id, source: style.content, scoped: true })
        .errors,
      [],
    );
  }
  assert.match(descriptor.scriptSetup.content, /GatewayDeploy/);
  assert.match(descriptor.template.content, /GatewayDisable/);
  assert.match(descriptor.scriptSetup.content, /GatewayDelete/);
  assert.match(descriptor.scriptSetup.content, /GatewayRemove/);
  assert.match(descriptor.scriptSetup.content, /GatewayRemoveDeploy/);
  assert.match(descriptor.scriptSetup.content, /feedback\.value\?\.show/);
  assert.doesNotMatch(descriptor.scriptSetup.content, /feedback\.show\(/);
  assert.match(descriptor.template.content, /删除网关/);
  assert.match(descriptor.template.content, /停止并删除服务器上的网关/);
  assert.doesNotMatch(descriptor.template.content, /远程网关默认继续运行/);
  assert.match(descriptor.template.content, /开发网关/);
  assert.match(descriptor.template.content, /删除/);
  assert.match(descriptor.template.content, /确认删除/);
  assert.match(descriptor.template.content, /<dialog/);
  assert.doesNotMatch(
    descriptor.scriptSetup.content,
    /globalThis\.confirm|window\.confirm/,
  );
  assert.doesNotMatch(
    descriptor.template.content,
    /globalThis\.confirm|window\.confirm/,
  );
  assert.match(descriptor.template.content, /sbaccess/);
  assert.match(descriptor.template.content, /导入网关备份/);
  assert.match(descriptor.template.content, /导出网关/);
  assert.match(descriptor.scriptSetup.content, /GatewayExport/);
  assert.match(descriptor.scriptSetup.content, /GatewayImport/);
  assert.match(descriptor.scriptSetup.content, /选择方式/);
  assert.match(descriptor.template.content, /手动输入/);
  assert.match(descriptor.template.content, /部署主机/);
  assert.match(descriptor.scriptSetup.content, /hostSource/);
  assert.match(descriptor.template.content, /class="wizard"/);
  assert.match(descriptor.template.content, /progressbar/);
  assert.match(descriptor.template.content, /class="create"/);
  assert.match(descriptor.template.content, /暂无本机服务器/);
  assert.match(descriptor.template.content, /暂无成员/);
  assert.match(descriptor.scriptSetup.content, /gateway:deploy/);
  assert.match(descriptor.scriptSetup.content, /startDeploy/);
  assert.doesNotMatch(descriptor.template.content, /class="grid"/);
  assert.doesNotMatch(
    descriptor.template.content,
    /个人模式保持不变|可部署在内网或公网|收到 \.sbaccess|不会把你的个人私钥/,
  );
  const css = descriptor.styles.map((style) => style.content).join("\n");
  assert.match(css, /var\(--surface\)/);
  assert.match(css, /var\(--muted\)/);
  assert.match(css, /var\(--blue\)/);
  assert.doesNotMatch(css, /#121a24|#1b2838|#a7b6ca/);
});
