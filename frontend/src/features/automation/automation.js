export const limits = Object.freeze({ targets: 10, scriptBytes: 65536 });
export function onlineTargets(tabs = []) {
  return tabs.filter((t) => t.state === "已连接" && !t.container && !t.parent);
}
export function targetOf(tab) {
  const s = tab.server;
  return {
    SessionID: tab.id,
    ServerID: s.ID,
    Name: s.Name,
    Host: s.Host,
    User: s.User,
    Port: s.Port,
  };
}
export function buildRequest(tabs, selected, name, body, timeout) {
  if (
    !name.trim() ||
    new TextEncoder().encode(name).length > 160 ||
    /[\0\r\n]/u.test(name)
  )
    throw new Error("请输入不超过160字节的单行名称");
  if (
    !body.trim() ||
    body.includes("\0") ||
    new TextEncoder().encode(body).length > limits.scriptBytes
  )
    throw new Error("脚本须为1至64KiB且不含NUL");
  if (!Number.isInteger(timeout) || timeout < 1 || timeout > 600)
    throw new Error("超时须为1至600秒整数");
  if (
    !selected.length ||
    selected.length > limits.targets ||
    new Set(selected).size !== selected.length
  )
    throw new Error("请选择1至10台不同的在线服务器");
  const online = onlineTargets(tabs);
  const targets = selected.map((id) => {
    const tab = online.find((t) => t.id === id);
    if (!tab) throw new Error("所选会话已离线，请重新选择");
    return targetOf(tab);
  });
  if (new Set(targets.map((t) => t.ServerID)).size !== targets.length)
    throw new Error("同一服务器只能选择一个会话");
  return { Targets: targets, Name: name, Body: body, TimeoutSeconds: timeout };
}
export const stateText = (state) =>
  ({
    queued: "排队",
    running: "执行中",
    finished: "已结束",
    succeeded: "成功",
    failed: "失败",
    timed_out: "超时",
    cancelled: "已取消",
    output_limit: "输出超限",
  })[state] || state;
