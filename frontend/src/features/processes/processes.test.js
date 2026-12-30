import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import * as Vue from "vue";
import * as icons from "lucide-vue-next";
import {
  parse,
  compileScript,
  compileStyle,
  compileTemplate,
} from "vue/compiler-sfc";
import { useSnapshot } from "./processes.js";

const tick = () => new Promise((resolve) => setImmediate(resolve));
const read = (file) => readFileSync(new URL(file, import.meta.url), "utf8");
async function panel(t, name, App, props) {
  const filename = name + ".vue",
    id = "data-v-" + name;
  const { descriptor, errors } = parse(read(filename), { filename });
  assert.deepEqual(errors, []);
  const script = compileScript(descriptor, { id });
  assert.deepEqual(
    compileTemplate({
      source: descriptor.template.content,
      id,
      filename,
      scoped: true,
      compilerOptions: { bindingMetadata: script.bindings },
    }).errors,
    [],
  );
  for (const style of descriptor.styles)
    assert.deepEqual(
      compileStyle({
        id,
        filename,
        source: style.src ? read(style.src) : style.content,
        scoped: true,
      }).errors,
      [],
    );
  const events = [];
  const bindings = {
    window: {
      go: { main: { App } },
      runtime: {
        ClipboardSetText: async (text) => events.push(["copy", text]),
      },
    },
    useSnapshot,
    bridgeApi: App,
  };
  for (const key of Object.keys(script.imports))
    bindings[key] ??= Vue[key] || icons[key];
  const component = Function(
    ...Object.keys(bindings),
    script.content
      .replace(/import[^;]+;/gs, "")
      .replace("export default", "return"),
  )(...Object.values(bindings));
  let vm;
  const renderer = Vue.createRenderer({
    createElement: () => ({}),
    insert() {},
    remove() {},
    parentNode() {},
    nextSibling() {},
  });
  const app = renderer.createApp({
    setup() {
      vm = component.setup(props, {
        emit: (...args) => events.push(args),
        expose() {},
      });
      return () => Vue.h("div");
    },
  });
  app.provide("workspace", { feedback: Vue.ref({ show: t.mock.fn() }) });
  app.mount({});
  await tick();
  t.after(() => app.unmount());
  return { vm, events };
}

test("进程定位、取消、确认及保护", async (t) => {
  const props = Vue.reactive({ id: "a", active: true, pid: 42 });
  const calls = [];
  const p = { Name: "web", PID: 42, Start: "12", CPU: 2 };
  const { vm } = await panel(
    t,
    "Processes",
    {
      ListProcesses: async () => [
        p,
        { PID: 1, Name: "init", Protected: true, CPU: 3 },
      ],
      ProcessDetail: async () => ({
        Exe: "/usr/bin/web",
        Cwd: "/",
        Cgroup: "/",
        Threads: 1,
        Nice: 0,
        Priority: 20,
        FD: 3,
        VSZ: 1024,
        Swap: 0,
      }),
      SignalProcess: async (...args) => calls.push(args),
    },
    props,
  );
  vm.dialog.value = { close() {}, showModal() {} };
  assert.equal(vm.visible.value.length, 1);
  assert.equal(vm.detail.value.PID, 42);
  vm.ask("KILL");
  vm.cancel();
  await vm.execute();
  assert.equal(calls.length, 0);
  vm.ask("TERM");
  await vm.execute();
  await tick();
  assert.deepEqual(calls, [["a", p, "TERM", true]]);
  vm.selected.value = "";
  await vm.refresh();
  await tick();
  assert.equal(vm.detail.value, undefined);
  props.pid = 1;
  await tick();
  vm.ask("KILL");
  assert.equal(vm.pending.value, null);
});

test("监听端口排序、搜索、复制和 TCP 限制", async (t) => {
  const props = Vue.reactive({ id: "a", active: true });
  const tcp = {
    Protocol: "TCP",
    Port: 443,
    Address: "[::]",
    Host: "::1",
    Owners: [{ Name: "web", PID: 42 }],
  };
  const udp = {
    Protocol: "UDP",
    Port: 53,
    Address: "*",
    Host: "127.0.0.1",
    Owners: [],
  };
  const { vm, events } = await panel(
    t,
    "Ports",
    { ListPorts: async () => [tcp, udp] },
    props,
  );
  assert.equal(vm.visible.value[0].Port, 53);
  vm.query.value = "web";
  assert.equal(vm.visible.value.length, 1);
  vm.tunnel(udp);
  vm.tunnel(tcp);
  await vm.copy(443);
  assert.deepEqual(events, [
    ["tunnel", 443, "::1"],
    ["copy", "443"],
  ]);
});

test("切换会话丢弃迟到响应，隐藏停止读取", async (t) => {
  const props = Vue.reactive({ id: "old", active: true });
  let finish;
  const calls = [];
  const { vm } = await panel(
    t,
    "Ports",
    {
      ListPorts: (id) => {
        calls.push(id);
        return id === "old" ? new Promise((resolve) => (finish = resolve)) : [];
      },
    },
    props,
  );
  props.id = "new";
  await tick();
  finish([{ Port: 80 }]);
  await tick();
  assert.deepEqual(vm.rows.value, []);
  props.active = false;
  await vm.refresh();
  assert.deepEqual(calls, ["old", "new"]);
});
