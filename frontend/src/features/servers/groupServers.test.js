import test from "node:test";
import assert from "node:assert/strict";
import { groupServers, renameGroup } from "./groupServers.js";

test("同名服务器按组区分，组内收藏优先，保留原服务器引用", () => {
  const a = { Name: "web", Group: "生产", Host: "a" };
  const b = { Name: "web", Group: "测试", Host: "b" };
  const c = { Name: "web", Group: "生产", Host: "c", Favorite: true };
  const servers = [a, b, c];
  const groups = groupServers(servers);
  assert.deepEqual(groups, [
    ["生产", [c, a]],
    ["测试", [b]],
  ]);
  assert.equal(groups[0][1][1], a);
  assert.deepEqual(servers, [a, b, c]);
});

test("缺少分组时归入默认分组，侧栏搜索不影响完整分组", () => {
  const servers = [{ Host: "db.example" }, { Group: "  ", User: "admin" }];
  assert.deepEqual(groupServers(servers, " DB.EXAMPLE "), [
    ["默认分组", [servers[0]]],
  ]);
  assert.deepEqual(groupServers(servers), [["默认分组", servers]]);
});

test("重命名分组会更新组内服务器，空名称回到默认分组", () => {
  const a = { ID: "1", Group: "cutbay" };
  const b = { ID: "2", Group: "common" };
  const c = { ID: "3", Group: "  " };
  const renamed = renameGroup([a, b, c], "cutbay", " 生产 ");
  assert.deepEqual(renamed, [{ ID: "1", Group: "生产" }, b, c]);
  assert.equal(renamed[1], b);
  assert.deepEqual(renameGroup([c], "默认分组", ""), [
    { ID: "3", Group: "默认分组" },
  ]);
});
