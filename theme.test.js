import test from "node:test";
import assert from "node:assert/strict";
import {
  themeAt,
  validTimes,
  startTheme,
  appearance,
  activeTheme,
} from "./theme.js";
import { nextTick } from "vue";
const normal = { mode: "auto", light: "07:00", dark: "19:00" };
const at = (hour, minute = 0) => new Date(2026, 11, 23, hour, minute);
test("自动模式在本地指定分钟切换，包含跨午夜", () => {
  for (const [hour, min, expected] of [
    [6, 59, "dark"],
    [7, 0, "light"],
    [18, 59, "light"],
    [19, 0, "dark"],
    [0, 0, "dark"],
  ])
    assert.equal(themeAt(normal, at(hour, min)), expected);
  const night = { mode: "auto", light: "21:20", dark: "05:45" };
  assert.equal(themeAt(night, at(0)), "light");
  assert.equal(themeAt(night, at(5, 45)), "dark");
  assert.equal(themeAt(night, at(21, 20)), "light");
});
test("忽略无效时刻，手动主题全天固定", () => {
  for (const v of ["", "24:00", "08:60", "07:00"])
    assert.equal(validTimes(v, "07:00"), false);
  for (const mode of ["light", "dark"])
    for (const hour of [0, 6, 12, 21])
      assert.equal(themeAt({ ...normal, mode }, at(hour)), mode);
});
test("系统唤醒、手动切换和持久化", async (t) => {
  const handlers = {};
  let stored;
  globalThis.window = { addEventListener: (k, f) => (handlers[k] = f) };
  globalThis.document = {
    documentElement: { dataset: {} },
    addEventListener: window.addEventListener,
  };
  globalThis.localStorage = { setItem: (k, v) => (stored = JSON.parse(v)) };
  t.mock.timers.enable({
    apis: ["Date", "setTimeout"],
    now: at(6, 59).getTime(),
  });
  startTheme();
  assert.equal(activeTheme.value, "dark");
  t.mock.timers.tick(60000);
  assert.equal(document.documentElement.dataset.theme, "light");
  t.mock.timers.setTime(at(21).getTime());
  handlers.visibilitychange();
  assert.equal(activeTheme.value, "dark");
  appearance.value.mode = "light";
  await nextTick();
  assert.equal(stored.mode, "light");
  handlers.focus();
  assert.equal(activeTheme.value, "light");
});
