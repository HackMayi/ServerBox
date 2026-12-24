import test from "node:test";
import assert from "node:assert/strict";
import { ref } from "vue";
import { useSSHConfigImport } from "./useSSHConfigImport.js";

test("原生选择后预览仅选择有效主机，确认只提交 token 和别名", async () => {
  const calls = [];
  const servers = ref([{ ID: "old" }]);
  const imported = [{ ID: "new", AuthMode: "agent", JumpID: "jump" }];
  const api = {
    SSHConfigOpen: async () => ({
      Token: "backend-token",
      Source: "config",
      Hosts: [
        { Alias: "app", Issues: [], Server: { Host: "app.example" } },
        { Alias: "bad", Issues: ["Include"], Server: {} },
      ],
    }),
    SSHConfigImport: async (...args) => {
      calls.push(args);
      return imported;
    },
  };
  const f = useSSHConfigImport({ api, servers, notify: () => {} });
  await f.choose();
  assert.deepEqual(f.selected.value, ["app"]);
  assert.equal(servers.value[0].ID, "old");
  f.preview.value.Hosts[0].Server.Host = "edited.example";
  await f.confirm();
  assert.deepEqual(calls, [["backend-token", ["app"]]]);
  assert.deepEqual(servers.value, imported);
  assert.equal(f.preview.value, null);
});
test("取消选择及提交失败不覆盖服务器", async () => {
  const servers = ref([{ ID: "old" }]);
  const api = {
    SSHConfigOpen: async () => null,
    SSHConfigImport: async () => {
      throw Error("预览已失效");
    },
  };
  const f = useSSHConfigImport({ api, servers, notify: () => {} });
  await f.choose();
  assert.equal(f.preview.value, null);
  assert.deepEqual(f.selected.value, []);
  f.preview.value = { Token: "expired" };
  f.selected.value = ["app"];
  await f.confirm();
  assert.match(f.error.value, /已失效/);
  assert.equal(servers.value[0].ID, "old");
  assert.equal(f.busy.value, false);
});
