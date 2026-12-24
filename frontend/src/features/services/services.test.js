import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import {
  parse,
  compileScript,
  compileStyle,
  compileTemplate,
} from "vue/compiler-sfc";
import * as Vue from "vue";
import * as icons from "lucide-vue-next";

const { descriptor, errors } = parse(
  readFileSync(new URL("./Services.vue", import.meta.url), "utf8"),
);
const id = "data-v-services",
  filename = "Services.vue";
const script = compileScript(descriptor, { id });
test("服务组件模板、样式和导入", () => {
  assert.deepEqual(errors, []);
  assert.deepEqual(
    compileTemplate({
      id,
      filename,
      source: descriptor.template.content,
      scoped: true,
      compilerOptions: { bindingMetadata: script.bindings },
    }).errors,
    [],
  );
  assert.deepEqual(
    compileStyle({
      id,
      filename,
      source: descriptor.styles[0].content,
      scoped: true,
    }).errors,
    [],
  );
  for (const name of Object.keys(script.imports))
    assert.ok(name in Vue || name in icons || name === "bridgeApi", name);
});
const tick = () => new Promise((resolve) => setImmediate(resolve));
async function setup(t, overrides = {}) {
  const stopped = [],
    calls = [];
  const App = {
    ListServices: async () => [
      {
        Name: "app.service",
        Description: "Web API",
        State: "active",
        Boot: "enabled",
      },
      {
        Name: "ssh.service",
        Protected: true,
        State: "inactive",
        Boot: "disabled",
      },
      { Name: "old.service", State: "failed", Boot: "disabled" },
    ],
    ServiceAction: async (...args) => calls.push(args),
    StopServiceLogs: async (key) => stopped.push(key),
    ...overrides,
  };
  let cleanup;
  const imports = Object.fromEntries(
    Object.keys(script.imports).map((k) => [k, Vue[k] || icons[k]]),
  );
  const bindings = {
    ...imports,
    inject: () => ({ feedback: Vue.ref({ show: t.mock.fn() }) }),
    bridgeApi: App,
    window: { go: { main: { App } } },
    onBeforeUnmount: (fn) => (cleanup = fn),
    onActivated() {},
    onDeactivated() {},
  };
  const component = Function(
    ...Object.keys(bindings),
    script.content
      .replace(/import[^;]+;/gs, "")
      .replace("export default", "return"),
  )(...Object.values(bindings));
  const props = Vue.reactive({
    active: true,
    id: "session",
    server: { Name: "test" },
  });
  const scope = Vue.effectScope();
  const vm = scope.run(() => component.setup(props, { expose() {} }));
  t.after(() => {
    cleanup();
    scope.stop();
  });
  vm.dialog.value = { close() {}, showModal() {} };
  await tick();
  return { vm, props, calls, stopped };
}
test("筛选、保护、取消和二次确认", async (t) => {
  const { vm, calls } = await setup(t);
  vm.query.value = "api";
  assert.equal(vm.rows.value.length, 1);
  vm.query.value = "";
  vm.filter.value = "failed";
  assert.equal(vm.rows.value[0].Name, "old.service");
  vm.filter.value = "all";
  vm.selected.value = "ssh.service";
  vm.ask("start");
  assert.equal(vm.pending.value, null);
  vm.selected.value = "app.service";
  vm.ask("stop");
  vm.cancel();
  await vm.execute();
  assert.equal(calls.length, 0);
  vm.ask("disable");
  await Promise.all([vm.execute(), vm.execute()]);
  assert.deepEqual(calls, [["session", "app.service", "disable"]]);
});
test("失活回收延迟打开的流，丢弃旧配置", async (t) => {
  let start, config;
  const { vm, props, stopped } = await setup(t, {
    StartServiceLogs: () => new Promise((r) => (start = r)),
    ServiceConfig: () => new Promise((r) => (config = r)),
  });
  vm.selected.value = "app.service";
  const a = vm.view("config"),
    b = vm.view("logs");
  props.active = false;
  start("late");
  config("old");
  await Promise.all([a, b]);
  assert.deepEqual(stopped, ["late"]);
  assert.equal(vm.text.value, "");
});
test("跨块中文解码和会话切换释放", async (t) => {
  const chunks = ["5A==", "uK0="];
  let finish;
  const { vm, props, stopped } = await setup(t, {
    StartServiceLogs: async () => "live",
    ReadServiceLogs: async () =>
      chunks.shift() || new Promise((r) => (finish = r)),
  });
  vm.selected.value = "app.service";
  const read = vm.view("logs");
  await tick();
  assert.equal(vm.text.value, "中");
  props.id = "next";
  finish("YQ==");
  await read;
  assert.deepEqual(stopped, ["live"]);
  assert.equal(vm.text.value, "");
});
