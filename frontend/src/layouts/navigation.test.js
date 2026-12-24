import test from "node:test";
import assert from "node:assert/strict";
import { matchCommands, navigation, hostPages, labels } from "./navigation.js";

test("页面入口唯一且每个 SSH 工具均有标题", () => {
  assert.equal(new Set(navigation.map(([id]) => id)).size, navigation.length);
  for (const id of hostPages) assert.ok(labels[id]);
  assert.equal(hostPages.has("overview"), false);
  assert.equal(hostPages.has("alerts"), false);
});
test("命令面板可组合搜索名称、分组和地址", () => {
  const entries = [
    { label: "连接 Web-01", hint: "dev@192.0.2.1", keywords: "测试环境" },
    { label: "连接 Web-02", hint: "dev@192.0.2.2", keywords: "生产环境" },
  ];
  assert.deepEqual(matchCommands(entries, " 测试 WEB "), entries.slice(0, 1));
  assert.equal(matchCommands(entries, "连接 192.0.2.2")[0], entries[1]);
  assert.deepEqual(matchCommands(entries, "missing"), []);
});
