import test from "node:test";
import assert from "node:assert/strict";
import { createPinia, setActivePinia } from "pinia";
import { nextTick } from "vue";
import { useSessionStore } from "./session.ts";
import { useSettingsStore } from "./settings.ts";
import { useWorkspaceStore } from "./workspace.ts";
test("Pinia 仅持久化设置白名单，认证和会话数据不写入存储", async (t) => {
  const prior = Object.getOwnPropertyDescriptor(globalThis, "localStorage");
  const saved = new Map();
  Object.defineProperty(globalThis, "localStorage", {
    configurable: true,
    value: {
      getItem: (key) => saved.get(key),
      setItem: (key, value) => saved.set(key, value),
    },
  });
  t.after(() => {
    if (prior) Object.defineProperty(globalThis, "localStorage", prior);
    else delete globalThis.localStorage;
  });
  const pinia = createPinia();
  setActivePinia(pinia);
  const session = useSessionStore();
  const settings = useSettingsStore();
  const workspace = useWorkspaceStore();
  session.tabs.push({
    id: "session",
    state: "已连接",
    secret: "private-password",
    server: { ID: "s", Key: "private-key" },
  });
  session.selected = "session";
  workspace.slots.push("session");
  settings.autoRetry = false;
  settings.recent = ["s"];
  settings.size = 19;
  await nextTick();
  assert.equal(session.online, true);
  assert.equal(saved.get("retry"), "false");
  assert.equal(saved.get("recent"), '["s"]');
  assert.doesNotMatch(
    JSON.stringify([...saved]),
    /private-password|private-key|session/,
  );
  pinia._s.clear();
  setActivePinia(createPinia());
  assert.equal(useSettingsStore().size, 19);
  assert.deepEqual(useSessionStore().tabs, []);
});
