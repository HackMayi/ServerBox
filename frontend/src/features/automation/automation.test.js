import test from "node:test";
import assert from "node:assert/strict";
import { buildRequest, onlineTargets } from "./automation.js";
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
  const tabs = Array.from({ length: 11 }, (_, i) => tab(String(i)));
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
