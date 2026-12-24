import type { SessionCode } from "../../types/index.ts";
const labels: Record<SessionCode, string> = {
  connecting: "连接中",
  connected: "已连接",
  disconnected: "已断开",
  locked: "等待解锁",
  networkError: "网络中断",
  reconnecting: "网络中断，等待重连",
  error: "连接失败",
};
export function sessionCode(state: string | undefined): SessionCode {
  if (state === labels.connected) return "connected";
  if (state === labels.connecting) return "connecting";
  if (state === labels.locked) return "locked";
  if (
    state === labels.disconnected ||
    state === "连接已断开" ||
    state === "未连接"
  )
    return "disconnected";
  if (state?.startsWith("网络中断，")) return "reconnecting";
  if (state?.startsWith("NETWORK:") || state?.startsWith(labels.networkError))
    return "networkError";
  return "error";
}
export function sessionText(code: SessionCode, detail = ""): string {
  return labels[code] + (detail ? " · " + detail : "");
}
export function isConnected(state: string | undefined): boolean {
  return sessionCode(state) === "connected";
}
export function isInterrupted(state: string | undefined): boolean {
  return ["networkError", "reconnecting"].includes(sessionCode(state));
}
export function reconnectState(delay: number, attempt: number): string {
  return `网络中断，${delay} 秒后重连（${attempt}/3）`;
}
export function retryDelay(
  state: string,
  enabled: boolean,
  attempt: number,
): number | null {
  return sessionCode(state) === "networkError" && enabled && attempt < 3
    ? ([2, 5, 10][attempt] ?? null)
    : null;
}
