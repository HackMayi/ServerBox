export function serverGroup(server) {
  return server.Group?.trim() || "默认分组";
}
export function renameGroup(servers, from, to) {
  const next = to.trim() || "默认分组";
  return servers.map((server) =>
    serverGroup(server) === from ? { ...server, Group: next } : server,
  );
}
export function groupServers(servers, filter = "") {
  const groups = new Map();
  const query = filter.trim().toLowerCase();
  for (const server of [...servers].sort(
    (a, b) => Number(!!b.Favorite) - Number(!!a.Favorite),
  )) {
    const group = serverGroup(server);
    if (
      query &&
      ![server.Name, group, server.User, server.Host]
        .join(" ")
        .toLowerCase()
        .includes(query)
    )
      continue;
    if (!groups.has(group)) groups.set(group, []);
    groups.get(group).push(server);
  }
  return [...groups];
}
