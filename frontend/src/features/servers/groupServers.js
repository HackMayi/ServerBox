export function groupServers(servers, filter = "") {
  const groups = new Map();
  const query = filter.trim().toLowerCase();
  for (const server of [...servers].sort(
    (a, b) => Number(!!b.Favorite) - Number(!!a.Favorite),
  )) {
    const group = server.Group?.trim() || "默认分组";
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
