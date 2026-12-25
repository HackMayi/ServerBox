export const limits = Object.freeze({ targets: 50, scriptBytes: 65536 });
export const builtinDiskTimeout = 180;
export function isBuiltinScript(script) {
  return !!script?.Builtin;
}
export function onlineTargets(tabs = []) {
  return tabs.filter((t) => t.state === "已连接" && !t.container && !t.parent);
}
export function analysisHosts(servers = [], tabs = []) {
  const online = new Map();
  for (const tab of onlineTargets(tabs)) {
    if (tab.server?.ID && !online.has(tab.server.ID))
      online.set(tab.server.ID, tab);
  }
  return servers.map((server) => ({
    server,
    tab: online.get(server.ID) || null,
    online: online.has(server.ID),
  }));
}
export function selectAllTargets(servers = [], limit = limits.targets) {
  return servers.slice(0, limit).map((server) => server.ID);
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
export function targetOfServer(server, tab) {
  return {
    SessionID: tab?.id || "",
    ServerID: server.ID,
    Name: server.Name,
    Host: server.Host,
    User: server.User,
    Port: server.Port,
  };
}
export function buildRequest(
  tabs,
  selected,
  name,
  body,
  timeout,
  servers = [],
) {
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
    throw new Error(`请选择1至${limits.targets}台不同的服务器`);
  const hosts = analysisHosts(servers, tabs);
  const byID = new Map(hosts.map((item) => [item.server.ID, item]));
  const online = onlineTargets(tabs);
  const targets = selected.map((id) => {
    const host = byID.get(id);
    if (host) return targetOfServer(host.server, host.tab);
    const tab = online.find((t) => t.id === id);
    if (!tab) throw new Error("所选服务器不存在或配置已变更，请重新选择");
    return targetOf(tab);
  });
  if (new Set(targets.map((t) => t.ServerID)).size !== targets.length)
    throw new Error("同一服务器只能选择一次");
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
