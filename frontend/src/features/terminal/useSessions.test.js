import test from "node:test";
import assert from "node:assert/strict";
import { effectScope, nextTick, ref } from "vue";
import { useSessions } from "./useSessions.js";
import { sessionText, reconnectState } from "./sessionState.ts";

function setup(t) {
  t.mock.timers.enable({ apis: ["Date", "setTimeout"], now: 100000 });
  const prior = Object.getOwnPropertyDescriptor(globalThis, "document");
  const scrolled = [];
  Object.defineProperty(globalThis, "document", {
    configurable: true,
    value: {
      getElementById: (id) => ({ scrollIntoView: () => scrolled.push(id) }),
    },
  });
  const scope = effectScope();
  t.after(() => {
    scope.stop();
    if (prior) Object.defineProperty(globalThis, "document", prior);
    else delete globalThis.document;
  });
  const refs = {
    tabs: ref([]),
    selected: ref(""),
    mode: ref("overview"),
    layout: ref("single"),
    slots: ref([]),
    pending: ref(),
    clock: ref(90000),
    lastSeen: ref({}),
    recent: ref([]),
    autoRetry: ref(true),
    confirmSessionClose: ref(true),
  };
  const panes = {};
  const handlers = {
    show: t.mock.fn(),
    navigate: t.mock.fn((mode) => {
      refs.mode.value = mode;
    }),
    unlock: t.mock.fn(),
    notify: t.mock.fn(),
    containerTerminal: t.mock.fn((container, label) => {
      const parent = refs.tabs.value.find(
        (tab) => tab.id === refs.selected.value,
      );
      const id = "exec-" + crypto.randomUUID();
      refs.tabs.value.push({
        id,
        parent: parent.id,
        server: parent.server,
        container,
        label,
        state: sessionText("connecting"),
      });
      sessions.select(id);
    }),
  };
  const sessions = scope.run(() =>
    useSessions({
      sessions: { tabs: refs.tabs, selected: refs.selected, panes },
      workspace: {
        mode: refs.mode,
        layout: refs.layout,
        slots: refs.slots,
        layouts: {
          single: [null, "单终端", 1],
          columns: [null, "左右分屏", 2],
        },
      },
      settings: {
        lastSeen: refs.lastSeen,
        recent: refs.recent,
        autoRetry: refs.autoRetry,
        confirmSessionClose: refs.confirmSessionClose,
      },
      pending: refs.pending,
      clock: refs.clock,
      handlers,
    }),
  );
  return { ...refs, ...handlers, ...sessions, panes, scope, scrolled };
}
const server = {
  ID: "host",
  Name: "主机",
  Host: "localhost",
  Port: 22,
  User: "root",
  Key: "key",
};

test("认证方式和跳板变化创建独立会话，Agent 重试无需密码框", (t) => {
  const s = setup(t);
  s.openServer({ ...server, Key: "", AuthMode: "agent", JumpID: "jump-a" });
  s.openServer({ ...server, Key: "", AuthMode: "agent", JumpID: "jump-b" });
  s.openServer({
    ...server,
    Key: "",
    AuthMode: "pass" + "word",
    JumpID: "jump-b",
  });
  assert.equal(s.tabs.value.length, 3);
  const first = s.tabs.value[0];
  first.state = sessionText("disconnected");
  s.retry(first);
  assert.equal(s.unlock.mock.callCount(), 0);
  assert.notEqual(s.tabs.value[0].id, first.id);
});

test("创建连接复制配置、传递凭据并选择终端，重复打开复用或显式复制", async (t) => {
  const s = setup(t);
  s.launch(server, "pass", true);
  const first = s.tabs.value[0];
  assert.match(first.id, /^[0-9a-f-]{36}$/);
  assert.deepEqual(first.server, server);
  assert.notEqual(first.server, server);
  assert.equal(first.secret, "pass");
  assert.equal(first.remember, true);
  assert.equal(first.state, sessionText("connecting"));
  assert.equal(s.selected.value, first.id);
  assert.equal(s.mode.value, "terminal");
  assert.deepEqual(s.slots.value, [first.id]);
  s.panes[first.id] = { focus: t.mock.fn() };
  await nextTick();
  assert.equal(s.panes[first.id].focus.mock.callCount(), 1);
  assert.deepEqual(s.scrolled, [first.id]);
  s.openServer({ ...server });
  assert.equal(s.tabs.value.length, 1);
  s.openServer(server, true);
  assert.equal(s.tabs.value.length, 2);
  assert.notEqual(s.tabs.value[1].id, first.id);
  s.openServer({ ...server, Host: "other" });
  assert.equal(s.tabs.value.length, 3);
});

test("重连替换旧 UUID、保留 server 引用和页面字段，更新子容器父 id 与分屏", (t) => {
  const s = setup(t);
  s.launch(server, "old");
  const previous = s.tabs.value[0];
  Object.assign(previous, {
    files: true,
    tunnelsOpened: true,
    dockerOpened: true,
    logsOpened: true,
    logTarget: "target",
    logTargets: ["target"],
  });
  s.tabs.value.push({
    id: "child",
    parent: previous.id,
    container: "container",
    server: previous.server,
  });
  s.layout.value = "columns";
  s.slots.value = [previous.id, "child"];
  s.mode.value = "docker";
  s.replaceSession(previous.id, previous.server, "new", true, 2);
  const replacement = s.tabs.value[0];
  assert.notEqual(replacement.id, previous.id);
  assert.equal(
    s.tabs.value.some((tab) => tab.id === previous.id),
    false,
  );
  assert.equal(replacement.server, previous.server);
  assert.equal(s.tabs.value[1].server, replacement.server);
  assert.equal(s.tabs.value[1].parent, replacement.id);
  assert.equal(s.selected.value, replacement.id);
  assert.deepEqual(s.slots.value, [replacement.id, "child"]);
  assert.equal(s.mode.value, "docker");
  assert.deepEqual(s.navigate.mock.calls[0].arguments, ["docker"]);
  assert.deepEqual(
    Object.fromEntries(
      [
        "files",
        "tunnelsOpened",
        "dockerOpened",
        "logsOpened",
        "logTarget",
        "logTargets",
      ].map((key) => [key, replacement[key]]),
    ),
    {
      files: true,
      tunnelsOpened: true,
      dockerOpened: true,
      logsOpened: true,
      logTarget: "target",
      logTargets: ["target"],
    },
  );
  assert.equal(replacement.secret, "new");
  assert.equal(replacement.remember, true);
  assert.equal(replacement.attempt, 2);
});

test("连接状态更新最近记录，按既有状态机延迟重试并重置稳定连接次数", (t) => {
  const s = setup(t);
  s.launch(server, "");
  let tab = s.tabs.value[0];
  s.recent.value = ["other", server.ID];
  s.sessionStatus(tab, sessionText("connected"));
  assert.equal(tab.since, s.clock.value);
  assert.deepEqual(s.lastSeen.value, { host: 100000 });
  assert.deepEqual(s.recent.value, ["host", "other"]);
  s.sessionStatus(tab, "NETWORK: lost");
  assert.equal(tab.state, reconnectState(2, 1));
  t.mock.timers.tick(1999);
  assert.equal(s.tabs.value[0], tab);
  t.mock.timers.tick(1);
  const old = tab;
  tab = s.tabs.value[0];
  assert.notEqual(tab.id, old.id);
  assert.equal(tab.server, old.server);
  assert.equal(tab.attempt, 1);
  s.sessionStatus(tab, sessionText("connected"));
  t.mock.timers.tick(30000);
  assert.equal(tab.attempt, 0);
  s.autoRetry.value = false;
  s.sessionStatus(tab, "NETWORK: lost");
  assert.equal(tab.state, sessionText("networkError", "lost"));
});

test("主动关闭递归移除子容器并清除重试和稳定连接计时器", (t) => {
  const s = setup(t);
  s.launch(server, "");
  const retrying = s.tabs.value[0];
  s.sessionStatus(retrying, "NETWORK: lost");
  s.tabs.value.push({
    id: "child",
    parent: retrying.id,
    container: "container",
  });
  s.requestClose(retrying);
  assert.deepEqual(s.tabs.value, []);
  t.mock.timers.tick(10000);
  assert.deepEqual(s.tabs.value, []);
  s.launch(server, "");
  const connected = s.tabs.value[0];
  connected.attempt = 2;
  s.sessionStatus(connected, sessionText("connected"));
  s.requestClose(connected);
  assert.equal(s.pending.value, connected);
  assert.deepEqual(s.show.mock.calls[0].arguments, ["close"]);
  assert.equal(s.tabs.value.length, 1);
  s.close(connected.id);
  t.mock.timers.tick(30000);
  assert.equal(connected.attempt, 2);
  assert.equal(s.selected.value, "");
  assert.deepEqual(s.slots.value, []);
});

test("关闭确认可切换，禁用时直接关闭在线主机及子容器", (t) => {
  const s = setup(t);
  s.confirmSessionClose.value = false;
  s.launch(server, "");
  const connected = s.tabs.value[0];
  s.sessionStatus(connected, sessionText("connected"));
  s.tabs.value.push({
    id: "child",
    parent: connected.id,
    container: "container",
    state: sessionText("connected"),
  });
  s.requestClose(connected);
  assert.deepEqual(s.tabs.value, []);
  assert.equal(s.show.mock.callCount(), 0);
  assert.equal(s.pending.value, undefined);

  s.confirmSessionClose.value = true;
  s.launch(server, "");
  const next = s.tabs.value[0];
  s.sessionStatus(next, sessionText("connected"));
  s.requestClose(next);
  assert.equal(s.tabs.value.length, 1);
  assert.equal(s.pending.value, next);
  assert.deepEqual(s.show.mock.calls[0].arguments, ["close"]);
});

test("scope 停止清除所有计时器，忽略迟到状态与排队的界面回调", async (t) => {
  const s = setup(t);
  s.launch(server, "");
  const retrying = s.tabs.value[0];
  s.sessionStatus(retrying, "NETWORK: lost");
  s.launch(server, "");
  const connected = s.tabs.value[1];
  connected.attempt = 2;
  s.sessionStatus(connected, sessionText("connected"));
  s.scope.stop();
  const state = retrying.state;
  s.sessionStatus(retrying, "NETWORK: late");
  t.mock.timers.tick(60000);
  await nextTick();
  assert.equal(s.tabs.value[0], retrying);
  assert.equal(retrying.state, state);
  assert.equal(connected.attempt, 2);
  assert.deepEqual(s.scrolled, []);
});

test("手动重试沿用密钥与解锁分支，容器经注入回调重建并关闭旧会话", (t) => {
  const s = setup(t);
  s.launch(server, "");
  const old = s.tabs.value[0];
  s.retry(old);
  const parent = s.tabs.value[0];
  assert.notEqual(parent.id, old.id);
  assert.equal(parent.server, old.server);
  s.sessionStatus(parent, sessionText("locked"));
  s.retry(parent);
  assert.deepEqual(s.unlock.mock.calls[0].arguments, [
    parent.server,
    parent.id,
  ]);
  const child = {
    id: "child",
    parent: parent.id,
    container: "container",
    label: "shell",
    server: parent.server,
  };
  s.tabs.value.push(child);
  s.retry(child);
  assert.equal(s.notify.mock.callCount(), 1);
  s.sessionStatus(parent, sessionText("connected"));
  s.retry(child);
  assert.deepEqual(s.containerTerminal.mock.calls[0].arguments, [
    "container",
    "shell",
  ]);
  assert.equal(
    s.tabs.value.some((tab) => tab.id === "child"),
    false,
  );
  assert.equal(s.tabs.value[1].parent, parent.id);
  assert.equal(s.selected.value, s.tabs.value[1].id);
});
