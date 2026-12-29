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
  readFileSync(new URL("./Docker.vue", import.meta.url), "utf8"),
);
const id = "data-v-docker";
const script = compileScript(descriptor, { id });
const template = compileTemplate({
  source: descriptor.template.content,
  id,
  filename: "Docker.vue",
  scoped: true,
  compilerOptions: { bindingMetadata: script.bindings },
});

test("Docker 单文件组件编译和作用域样式", () => {
  assert.deepEqual(errors, []);
  assert.deepEqual(template.errors, []);
  assert.deepEqual(
    compileStyle({
      source: descriptor.styles[0].content,
      scoped: true,
      id,
      filename: "Docker.vue",
    }).errors,
    [],
  );
});

test("模拟 SSH 会话、事件、取消和确认", async (t) => {
  const calls = [],
    events = [];
  const container = {
    ID: "a".repeat(64),
    Name: "web",
    State: "running",
    Project: "demo",
  };
  const App = {
    DockerSwarmRole: async () => "manager",
    DockerContainers: async () => [container],
    DockerStats: async () => [],
    DockerAction: async (...args) => calls.push(args),
  };
  const props = Vue.reactive({
    active: true,
    id: "session",
    server: { Name: "test" },
  });
  const scope = Vue.effectScope();
  t.after(() => scope.stop());
  let cleanup;
  const show = t.mock.fn();
  const bindings = {
    inject: () => ({ feedback: Vue.ref({ show }) }),
    computed: Vue.computed,
    ref: Vue.ref,
    watch: Vue.watch,
    ...Object.fromEntries(
      script.imports
        ? Object.keys(script.imports)
            .filter((k) => k in icons)
            .map((k) => [k, icons[k]])
        : [],
    ),
    SwarmPanel: {},
    bridgeApi: App,
    window: { go: { main: { App } } },
    onBeforeUnmount: (fn) => {
      cleanup = fn;
    },
  };
  // Run the compiled setup against a private bridge, without a DOM or Wails runtime.
  const component = Function(
    ...Object.keys(bindings),
    script.content
      .replace(/import[^;]+;/gs, "")
      .replace("export default", "return"),
  )(...Object.values(bindings));
  const vm = scope.run(() =>
    component.setup(props, {
      emit: (...args) => events.push(args),
      expose() {},
    }),
  );
  t.after(() => cleanup());
  await new Promise((resolve) => setImmediate(resolve));
  assert.equal(vm.projects.value[0].members.length, 1);
  vm.dialog.value = { close() {}, showModal() {} };
  vm.ask("stop", "web", [container]);
  vm.cancel();
  await vm.execute();
  assert.equal(calls.length, 0);
  vm.ask("restart", "web", [container]);
  await vm.execute();
  assert.deepEqual(calls, [["session", "restart", container.ID]]);
  assert.equal(show.mock.callCount(), 1);
  assert.equal(show.mock.calls[0].arguments[2], true);
  await new Promise((resolve) => setImmediate(resolve));
  const render = Vue.compile(descriptor.template.content);
  let tree;
  const app = Vue.createSSRApp({
    render() {
      tree = render(Vue.proxyRefs(vm), []);
      return Vue.h("div");
    },
  });
  app.component("SwarmPanel", bindings.SwarmPanel);
  for (const name of Object.keys(script.imports))
    if (name in icons) app.component(name, icons[name]);
  const { renderToString } = await import("vue/server-renderer");
  await renderToString(app);
  function visit(node) {
    if (node?.type === "button" && /emit\(/.test(String(node.props?.onClick)))
      node.props.onClick();
    if (Array.isArray(node?.children)) node.children.forEach(visit);
  }
  visit(tree);
  assert.deepEqual(events, [
    ["logs", container.ID, "web"],
    ["shell", container.ID, "web"],
  ]);
  const task = {
    ...container,
    ID: "b".repeat(64),
    SwarmID: "x".repeat(25),
    SwarmName: "demo_api",
    TaskID: "t".repeat(25),
    State: "created",
  };
  App.DockerContainers = async () => [container, task];
  App.DockerSwarmRole = async () => "worker";
  await vm.refresh();
  assert.equal(vm.projects.value[0].members.length, 1);
  vm.openService(task, true);
  assert.equal(vm.tab.value, 0);
  assert.equal(vm.jump.value, null);
  App.DockerSwarmRole = async () => "manager";
  await vm.refresh();
  vm.query.value = "demo_api";
  assert.equal(vm.rows.value[0].ID, task.ID);
  vm.openService(task, true);
  assert.equal(vm.jump.value.service, task.SwarmID);
  assert.equal(vm.jump.value.remove, true);
  assert.equal(vm.tab.value, 3);
  await Vue.nextTick();
  vm.tab.value = 0;
  await Vue.nextTick();
  assert.equal(vm.jump.value, null);
  vm.ask("stopRemove", "web", [container]);
  props.id = "other";
  props.active = false;
  await Vue.nextTick();
  await vm.execute();
  assert.equal(calls.length, 1);
  assert.deepEqual(vm.rows.value, []);
});
