import test from "node:test";
import assert from "node:assert/strict";
import {
  sessionCode,
  sessionText,
  isConnected,
  isInterrupted,
  reconnectState,
  retryDelay,
} from "./sessionState.ts";
test("状态码兼容旧文案、原始网络错误和手动断开", () => {
  for (const [text, code] of [
    ["连接中", "connecting"],
    ["已连接", "connected"],
    ["等待解锁", "locked"],
    ["连接已断开", "disconnected"],
    ["已断开", "disconnected"],
    ["NETWORK: EOF", "networkError"],
    ["网络中断 · EOF", "networkError"],
    ["身份验证失败", "error"],
  ])
    assert.equal(sessionCode(text), code);
  assert.equal(isConnected(sessionText("connected")), true);
  assert.equal(isInterrupted("NETWORK: EOF"), true);
  assert.equal(isInterrupted(sessionText("disconnected")), false);
});
test("网络错误按 2/5/10 秒重连，耗尽或禁用后停止，成功后不触发重连", () => {
  assert.deepEqual(
    [0, 1, 2, 3].map((attempt) => retryDelay("NETWORK: EOF", true, attempt)),
    [2, 5, 10, null],
  );
  assert.equal(retryDelay("NETWORK: EOF", false, 0), null);
  assert.equal(retryDelay(sessionText("connected"), true, 0), null);
  assert.equal(sessionCode(reconnectState(2, 1)), "reconnecting");
  assert.equal(isInterrupted(reconnectState(5, 2)), true);
  assert.equal(sessionCode(sessionText("disconnected")), "disconnected");
});
