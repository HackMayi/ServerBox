import test from "node:test";
import assert from "node:assert/strict";
import { effectScope, ref, nextTick } from "vue";
import {
  sample,
  historyFor,
  metricsFor,
  setIntervalSeconds,
  useMetrics,
  chartPath,
} from "./metrics.js";

const raw = {
  cpu: [100, 50],
  cores: { 0: [50, 10] },
  MemTotal: 100,
  MemAvailable: 20,
  SwapTotal: 0,
  SwapFree: 0,
  net: { eth0: [300, 500] },
  io: { sda: [20, 30] },
  disk: [3, 4],
  os: "Linux",
};
const later = {
  ...raw,
  cpu: [200, 75],
  cores: { 0: [100, 35] },
  net: { eth0: [2300, 4500] },
  io: { sda: [24, 38] },
};

test("按实际时间计算 CPU、核心、网络与扇区速率，缺失和重置保留空值", () => {
  const first = sample(raw, null, 1000);
  assert.equal(first.cpu, null);
  assert.equal(first.rx, null);
  assert.equal(first.swap, null);
  const second = sample(later, first, 3000);
  assert.deepEqual(second.metrics, {
    cpu: 75,
    memory: 80,
    disk: 75,
    rx: 1000,
    tx: 2000,
    os: "Linux",
    time: 3000,
  });
  assert.deepEqual(second.cores, [["0", 50]]);
  assert.equal(second.read, 1024);
  assert.equal(second.write, 2048);
  const reset = sample(raw, second, 4000);
  assert.equal(reset.cpu, null);
  assert.equal(reset.tx, null);
  assert.equal(sample(raw, first, 2000).rx, 0);
  assert.deepEqual(sample({}, first, 2000).metrics, {
    cpu: null,
    memory: null,
    disk: null,
    rx: null,
    tx: null,
    os: null,
    time: 2000,
  });
});

function mock(t, request) {
  t.mock.timers.enable({ apis: ["Date", "setTimeout"], now: 100000000 });
  const storage = {};
  Object.defineProperties(storage, {
    getItem: { value: (k) => storage[k] },
    setItem: { value: (k, v) => (storage[k] = v) },
    removeItem: { value: (k) => delete storage[k] },
  });
  const scope = effectScope();
  const tabs = ref([]);
  const prior = ["window", "localStorage"].map((k) => [
    k,
    Object.getOwnPropertyDescriptor(globalThis, k),
  ]);
  Object.defineProperty(globalThis, "localStorage", {
    value: storage,
    configurable: true,
  });
  globalThis.window = { go: { main: { App: { Metrics: request } } } };
  scope.run(() => useMetrics(tabs));
  t.after(() => {
    scope.stop();
    for (const [k, d] of prior)
      if (d) Object.defineProperty(globalThis, k, d);
      else delete globalThis[k];
  });
  return { tabs, storage, scope };
}
test("跨日采样保留有界历史，只淘汰监控命名空间内的旧主机", async (t) => {
  const { tabs, storage } = mock(t, async () => raw);
  storage.unrelated = "preserve";
  tabs.value = [tab("a")];
  await nextTick();
  setIntervalSeconds("a", 30);
  for (let i = 0; i < 2900; i++) {
    t.mock.timers.tick(30000);
    await nextTick();
  }
  const job = metricsFor("a");
  assert.equal(job.recent.length, 121);
  assert.ok(job.minutes.length >= 1440 && job.minutes.length <= 1441);
  for (const minutes of [5, 30, 60, 1440]) {
    const span = minutes * 60000;
    const points = historyFor(job, span);
    assert.ok(
      points[0].time >= job.time - span &&
        points[0].time < job.time - span + 60000,
    );
    assert.equal(points.at(-1).time, job.time);
    assert.ok(points.every((p, i) => !i || p.time > points[i - 1].time));
  }
  tabs.value = Array.from({ length: 10 }, (_, i) => ({
    ...tab(String(i)),
    server: { ID: `server-${i}` },
  }));
  await nextTick();
  assert.equal(storage.unrelated, "preserve");
  assert.equal(Object.keys(storage).length, 9);
});

const tab = (id) => ({ id, server: { ID: "s" }, state: "已连接" });

test("按服务器去重、共享频率、过滤容器和离线标签，重连恢复历史", async (t) => {
  const calls = [];
  const { tabs, storage, scope } = mock(t, async (id) => {
    calls.push(id);
    return calls.length === 1 ? raw : later;
  });
  tabs.value = [
    tab("a"),
    tab("b"),
    { ...tab("c"), container: true },
    { ...tab("d"), state: "连接中" },
  ];
  await nextTick();
  assert.deepEqual(calls, ["a"]);
  assert.equal(metricsFor("c"), undefined);
  assert.equal(metricsFor("a"), metricsFor("b"));
  setIntervalSeconds("b", 1);
  t.mock.timers.tick(1000);
  await nextTick();
  assert.equal(tabs.value[1].metrics.rx, 2000);
  assert.equal(tabs.value[1].metrics, tabs.value[0].metrics);
  tabs.value.shift();
  await nextTick();
  t.mock.timers.tick(1000);
  await nextTick();
  assert.deepEqual(calls, ["a", "a", "b"]);
  tabs.value = [];
  await nextTick();
  assert.equal(metricsFor("b"), undefined);
  assert.equal(Object.keys(storage).length, 1);
  t.mock.timers.tick(70000);
  tabs.value = [tab("e")];
  await nextTick();
  assert.equal(historyFor(metricsFor("e"), 300000).length, 2);
  assert.equal(tabs.value[0].metrics.cpu, null);
  scope.stop();
  t.mock.timers.tick(30000);
  assert.equal(calls.length, 4);
});

test("未完成请求不重叠，断开后忽略迟到结果", async (t) => {
  let finish,
    calls = 0;
  const { tabs, storage } = mock(t, () => {
    calls++;
    return new Promise((resolve) => (finish = resolve));
  });
  tabs.value = [tab("a")];
  await nextTick();
  setIntervalSeconds("a", 1);
  t.mock.timers.tick(30000);
  assert.equal(calls, 1);
  tabs.value[0].state = "已断开";
  await nextTick();
  finish(raw);
  await nextTick();
  assert.equal(tabs.value[0].metrics, null);
  assert.equal(Object.keys(storage).length, 0);
});

test("存储不可用时继续采集，失败后清除旧值并断开曲线", async (t) => {
  let count = 0;
  const { tabs } = mock(t, async () => {
    if (++count === 2) throw Error();
    return raw;
  });
  delete globalThis.localStorage;
  tabs.value = [tab("a")];
  await nextTick();
  t.mock.timers.tick(5000);
  await nextTick();
  assert.equal(tabs.value[0].metrics, null);
  t.mock.timers.tick(5000);
  await nextTick();
  const job = metricsFor("a");
  assert.equal(job.current.rx, null);
  assert.equal(job.current.memory, 80);
  assert.equal(
    chartPath(historyFor(job, 60000), "memory", job.time, 60000, 100).split("M")
      .length,
    3,
  );
});
