import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { compileScript, compileStyle, parse } from "vue/compiler-sfc";
import { effectScope, nextTick, ref } from "vue";
import { createAlerts } from "./alerts.js";

function setup(t, options = {}, probe = async () => []) {
  let now = 1000000,
    saved;
  const calls = [],
    toast = [],
    desktop = [];
  const storage = () => ({
    getItem: () => saved,
    setItem: (_, v) => {
      saved = v;
    },
  });
  const api = () => ({
    AlertDesktop: (text) => desktop.push(text),
    AlertCheck: (...args) => {
      calls.push(args);
      return probe();
    },
  });
  const store = createAlerts(storage, api, () => now);
  const tabs = ref([
    {
      id: "session",
      server: { ID: "a", Name: "主机", Key: "private-key" },
      state: "已连接",
    },
  ]);
  store.configure("a", { enabled: true, ...options });
  const scope = effectScope();
  t.after(() => scope.stop());
  const { unread } = scope.run(() =>
    store.useAlerts(tabs, (text) => toast.push(text)),
  );
  async function step(ms, patch) {
    now += ms;
    Object.assign(tabs.value[0], patch);
    await nextTick();
    await nextTick();
  }
  const cpu = (value, ms = 10000) =>
    step(ms, { metrics: { time: now + ms, cpu: value } });
  return {
    store,
    tabs,
    toast,
    desktop,
    calls,
    unread,
    step,
    cpu,
    reload: () => createAlerts(storage, api),
    saved: () => saved,
  };
}

test("连续有效采样、去重、恢复及冷却", async (t) => {
  const { cpu, toast, desktop, calls } = setup(t, { seconds: 10, cooldown: 1 });
  for (const v of [90, null, 95]) await cpu(v);
  assert.equal(toast.length, 0);
  await cpu(95);
  await cpu(95);
  await cpu(null);
  await cpu(88);
  assert.equal(toast.length, 2);
  assert.match(toast[1], /恢复/);
  await cpu(91);
  await cpu(93);
  assert.equal(toast.length, 2);
  await cpu(95);
  assert.equal(toast.length, 3);
  assert.deepEqual([...desktop, ...calls], []);
});

test("忽略容器、重放、陈旧样本与重复会话", async (t) => {
  const { tabs, cpu, step, toast } = setup(t, { seconds: 0 });
  tabs.value.push({ ...tabs.value[0], container: "x", state: "网络中断" });
  await step(0, { metrics: { time: 1, cpu: 100 } });
  await cpu(95);
  tabs.value.push({ ...tabs.value[0], id: "copy" });
  await cpu(20, 0);
  assert.equal(toast.length, 1);
  await step(0, { state: "已断开" });
  assert.equal(toast.length, 1);
});

test("静音保留历史，重连更换会话后恢复，持久化仅保留必要信息", async (t) => {
  const { step, toast, desktop, unread, reload, saved } = setup(t, {
    desktop: true,
    until: 1001000,
  });
  await step(0, { state: "网络中断，2 秒后重连" });
  await step(2000, { state: "连接中", id: "new" });
  await step(500, { state: "已连接" });
  assert.equal(unread.value, 2);
  assert.equal(toast.length, 1);
  assert.deepEqual(desktop, toast);
  assert.doesNotMatch(saved(), /private-key/);
  const restored = reload();
  restored.mark(restored.history.value[0]);
  assert.equal(reload().unread.value, 1);
  restored.mark();
  assert.equal(reload().unread.value, 0);
  restored.clear();
  assert.equal(reload().history.value.length, 0);
});

test("检查限频，失败不能判为恢复，禁用后忽略返回结果", async (t) => {
  let resolve;
  const results = [
    ["api.service"],
    Error(),
    [],
    new Promise((r) => {
      resolve = r;
    }),
  ];
  const { store, step, calls, toast } = setup(
    t,
    { systemd: true, cooldown: 0 },
    async () => {
      const result = results.shift();
      if (result instanceof Error) throw result;
      return result;
    },
  );
  const tick = (ms) => step(ms, { metrics: {} });
  await tick(119999);
  assert.deepEqual(calls, [["session", "systemd"]]);
  await tick(1);
  assert.equal(store.status.value.size, 1);
  assert.equal(toast.length, 1);
  await tick(120000);
  assert.match(toast[1], /恢复/);
  await tick(120000);
  store.configure("a", {});
  await nextTick();
  resolve(["late.service"]);
  await nextTick();
  assert.equal(toast.length, 2);
});

test("冷却期内新增的异常在持续存在时补报，原有异常不重复", async (t) => {
  let items = ["a (1)"];
  const { step, toast } = setup(
    t,
    { docker: true, cooldown: 4 },
    async () => items,
  );
  await nextTick();
  items = [...items, "b (2)"];
  await step(120000, { metrics: {} });
  assert.equal(toast.length, 1);
  await step(120000, { metrics: {} });
  assert.match(toast[1], /b \(2\)/);
  await step(240000, { metrics: {} });
  assert.equal(toast.length, 2);
});

test("页面脚本、模板和作用域样式可在内存编译", () => {
  const { descriptor, errors } = parse(
    readFileSync(new URL("./Alerts.vue", import.meta.url), "utf8"),
  );
  assert.deepEqual(errors, []);
  compileScript(descriptor, { id: "alerts", inlineTemplate: true });
  assert.deepEqual(
    compileStyle({
      id: "data-v-alerts",
      source: descriptor.styles[0].content,
      scoped: true,
    }).errors,
    [],
  );
});
