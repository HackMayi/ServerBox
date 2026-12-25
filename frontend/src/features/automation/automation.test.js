import test from "node:test";
import assert from "node:assert/strict";
import {
  analysisHosts,
  buildRequest,
  onlineTargets,
  selectAllTargets,
} from "./automation.js";
const tab = (id, extra = {}) => ({
  id,
  state: "已连接",
  server: {
    ID: id,
    Name: id,
    Host: "example.invalid",
    User: "tester",
    Port: 22,
  },
  ...extra,
});
const server = (id, extra = {}) => ({
  ID: id,
  Name: id,
  Host: "example.invalid",
  User: "tester",
  Port: 22,
  ...extra,
});
test("only manually selected online host sessions enter a fixed request", () => {
  const tabs = [
    tab("a"),
    tab("b"),
    tab("c", { container: "container" }),
    tab("d", { state: "已断开" }),
    tab("e", { parent: "a" }),
  ];
  assert.equal(onlineTargets(tabs).length, 2);
  const request = buildRequest(tabs, ["a"], "检查", "echo test", 60);
  tabs[0].server.Name = "changed";
  assert.equal(request.Targets[0].Name, "a");
  assert.equal(request.Body, "echo test");
  assert.throws(() => buildRequest(tabs, ["c"], "x", "true", 60));
  assert.throws(() => buildRequest(tabs, ["d"], "x", "true", 60));
});
test("strict limits reject duplicate hosts, stale targets, oversized scripts and timeouts", () => {
  for (const ids of [[], ["a", "a"], ["missing"]])
    assert.throws(() => buildRequest([tab("a")], ids, "x", "true", 60));
  assert.throws(() =>
    buildRequest([tab("a")], ["a"], "x", "中".repeat(22000), 60),
  );
  assert.throws(() => buildRequest([tab("a")], ["a"], "x", "true", 1.5));
  const tabs = Array.from({ length: 51 }, (_, i) => tab(String(i)));
  assert.throws(() =>
    buildRequest(
      tabs,
      tabs.map((t) => t.id),
      "x",
      "true",
      60,
    ),
  );
  tabs[1].server.ID = tabs[0].server.ID;
  assert.throws(() => buildRequest(tabs, ["0", "1"], "x", "true", 60));
});
test("offline servers can be selected and all configured hosts stay within the batch limit", () => {
  const servers = [server("a"), server("b"), server("c")];
  const tabs = [tab("a")];
  const hosts = analysisHosts(servers, tabs);
  assert.equal(hosts.filter((item) => item.online).length, 1);
  const request = buildRequest(tabs, ["b", "c"], "磁盘", "df -h", 180, servers);
  assert.deepEqual(
    request.Targets.map((item) => [item.ServerID, item.SessionID]),
    [
      ["b", ""],
      ["c", ""],
    ],
  );
  const many = Array.from({ length: 12 }, (_, i) => server(String(i)));
  assert.equal(selectAllTargets(many).length, 12);
  assert.equal(
    selectAllTargets(Array.from({ length: 60 }, (_, i) => server(String(i))))
      .length,
    50,
  );
});
