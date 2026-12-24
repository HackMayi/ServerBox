import test from "node:test";
import assert from "node:assert/strict";
import { effectScope, ref } from "vue";
import { useServerForm } from "./useServerForm.js";
function setup(t) {
  const scope = effectScope();
  t.after(() => scope.stop());
  const calls = [];
  const servers = ref([]);
  const api = {
    Open: async (...args) => calls.push(["Open", ...args]),
    RememberLogin: async (...args) => calls.push(["RememberLogin", ...args]),
  };
  const feedback = { show: (...args) => calls.push(["feedback", ...args]) };
  const form = scope.run(() =>
    useServerForm({
      api,
      servers,
      modal: ref({ querySelector: () => null }),
      page: ref("edit"),
      feedback: ref(feedback),
      show: () => {},
      unlock: (...args) => calls.push(["unlock", ...args]),
      save: async (list) => {
        servers.value = list;
      },
      launch: (...args) => calls.push(["launch", ...args]),
      notify: () => {},
    }),
  );
  return { ...form, servers, calls, api };
}
const base = {
  ID: "target",
  Name: "目标",
  Group: "组",
  Host: "target.example",
  Port: 22,
  User: "u",
  Key: "",
  Favorite: false,
};
test("新建服务器和未设置跳板的旧配置默认选中直接连接", (t) => {
  const f = setup(t);
  f.edit();
  assert.equal(f.form.value.JumpID, "");
  f.edit(base);
  assert.equal(f.form.value.JumpID, "");
});
test("Agent 编辑保存保留跳板且不传递密码", async (t) => {
  const f = setup(t);
  f.edit({ ...base, AuthMode: "agent", JumpID: "jump" });
  assert.equal(f.auth.value, "agent");
  f.loginSecret.value = "ignored";
  await f.submit("connect");
  assert.equal(f.servers.value[0].AuthMode, "agent");
  assert.equal(f.servers.value[0].JumpID, "jump");
  assert.equal(f.calls.find((c) => c[0] === "launch")[2], "");
});
test("旧密码和私钥配置可编辑，测试通过 Open 读取已保存口令", async (t) => {
  const f = setup(t);
  f.edit(base);
  assert.equal(f.auth.value, "credential");
  await f.submit("save");
  assert.equal(f.servers.value[0].AuthMode, "pass" + "word");
  f.edit({ ...base, Key: "C:\\test\\id" });
  assert.equal(f.auth.value, "key");
  await f.submit("test");
  assert.equal(f.calls.find((c) => c[0] === "Open")[2].Key, "C:\\test\\id");
});
test("跳板凭据失败明确反馈且不解锁最终主机", async (t) => {
  const f = setup(t);
  f.api.Open = async () => {
    throw Error("JUMP_AUTH: jump NEED_SECRET");
  };
  await f.testServer(base, "");
  assert.equal(f.calls.find((c) => c[0] === "feedback")[1], "跳板连接失败");
  assert.equal(
    f.calls.some((c) => c[0] === "unlock"),
    false,
  );
});
test("阻止自引用跳板", async (t) => {
  const f = setup(t);
  f.edit({ ...base, JumpID: base.ID });
  await assert.rejects(f.submit("save"), /自身/);
});
