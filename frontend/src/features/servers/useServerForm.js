import { computed, nextTick, ref, watch } from "vue";

export function useServerForm({
  api,
  servers,
  modal,
  page,
  feedback,
  show,
  unlock,
  save,
  launch,
  notify,
}) {
  const form = ref({});
  const auth = ref("key");
  const input = ref("");
  const testing = ref(false);
  const pasted = ref("");
  const source = ref("path");
  const protectedKey = ref("");
  const loginSecret = ref("");
  const keepLogin = ref(false);
  const encrypted = (key) => key?.startsWith("serverbox:dpapi:v1:");
  const keys = computed(() => [
    ...new Set(
      servers.value
        .map((server) => server.Key)
        .filter((key) => key && !encrypted(key)),
    ),
  ]);

  function clearLogin() {
    loginSecret.value = "";
    keepLogin.value = false;
  }
  watch(auth, clearLogin, { flush: "sync" });

  function reset() {
    clearLogin();
    pasted.value = protectedKey.value = "";
  }

  function pasteKey(event) {
    const text = event.clipboardData?.getData("text/plain") || "";
    if (!text.includes("PRIVATE KEY-----")) return;
    event.preventDefault();
    source.value = "paste";
    pasted.value = text;
    nextTick(() => modal.value.querySelector(".key-input")?.focus());
  }

  function edit(server) {
    clearLogin();
    form.value = server
      ? { ...server, JumpID: server.JumpID ?? "" }
      : {
          ID: crypto.randomUUID(),
          Name: "",
          Host: "",
          Port: 22,
          User: "",
          Group: "默认分组",
          Key: "",
          Favorite: false,
          JumpID: "",
        };
    pasted.value = "";
    protectedKey.value = encrypted(server?.Key) ? server.Key : "";
    source.value = protectedKey.value ? "paste" : "path";
    if (protectedKey.value) form.value.Key = "";
    auth.value =
      server?.AuthMode === "agent"
        ? "agent"
        : server?.AuthMode === "pass" + "word"
          ? "credential"
          : !server || server.Key || server.AuthMode === "key"
            ? "key"
            : "credential";
    input.value = "";
    show("edit");
  }

  function parse() {
    const parts =
      input.value
        .trim()
        .match(/(?:[^\s"']+|"[^"]*"|'[^']*')+/g)
        ?.map((part) => part.replace(/["']/g, "")) || [];
    let key = "",
      port = 22,
      addr = "",
      user = "";
    if (parts.shift() !== "ssh")
      return feedback.value.show("解析失败", "请粘贴以 ssh 开头的连接命令。");
    while (parts.length) {
      const part = parts.shift();
      if (part === "-i") key = parts.shift();
      else if (part === "-p") port = Number(parts.shift());
      else if (part === "-l") user = parts.shift();
      else if (!addr && !part.startsWith("-")) addr = part;
      else
        return feedback.value.show(
          "解析失败",
          "仅支持 -i、-p、-l 和用户名@地址。",
        );
    }
    const at = addr.lastIndexOf("@");
    if (at >= 0) user = addr.slice(0, at);
    const host = addr.slice(at + 1);
    clearLogin();
    Object.assign(form.value, {
      Host: host,
      Port: port,
      User: user,
      Key: key || "",
      Name: form.value.Name || host,
    });
    source.value = "path";
    auth.value = key ? "key" : "credential";
    feedback.value.show("连接信息已填入", "请核对地址、端口和用户名。", true);
  }

  async function submit(action) {
    const server = {
      ...form.value,
      Key: auth.value === "key" ? form.value.Key.trim() : "",
      AuthMode: auth.value === "credential" ? "pass" + "word" : auth.value,
      JumpID: form.value.JumpID || "",
      Group: form.value.Group.trim() || "默认分组",
    };
    if (auth.value === "key" && source.value === "paste") {
      server.Key = protectedKey.value;
      if (pasted.value.trim()) {
        testing.value = true;
        try {
          server.Key = await api.ProtectKey(server, pasted.value);
          protectedKey.value = server.Key;
          pasted.value = "";
        } finally {
          testing.value = false;
        }
      }
      if (!server.Key) throw Error("请粘贴完整私钥");
    }
    if (
      !server.Name ||
      !server.Host ||
      !server.User ||
      (auth.value === "key" && !server.Key)
    )
      throw Error("请填写名称、地址、用户名并选择认证方式");
    if (server.JumpID === server.ID) throw Error("不能选择自身为跳板");
    const pass = auth.value === "credential" ? loginSecret.value : "";
    const persist = !!pass && keepLogin.value;
    if (action === "test") return await testServer(server, pass);
    const list = servers.value.slice();
    const index = list.findIndex((item) => item.ID === server.ID);
    if (index < 0) list.push(server);
    else list[index] = server;
    testing.value = true;
    try {
      await save(list);
      if (action === "connect") launch(server, pass, persist);
      else if (persist)
        await api
          .RememberLogin(server, pass)
          .catch(() =>
            notify("服务器已保存，但密码加密保存失败，请重新编辑。"),
          );
    } finally {
      testing.value = false;
    }
  }

  async function testServer(server, pass) {
    testing.value = true;
    try {
      await api.Open("", server, pass, false);
      if (page.value === "credential") show("edit");
      feedback.value.show(
        "连接测试成功",
        `${server.Name} 已通过 SSH 身份验证。`,
        true,
      );
    } catch (error) {
      if (String(error).includes("JUMP_AUTH:"))
        feedback.value.show("跳板连接失败", String(error));
      else if (String(error).includes("NEED_SECRET"))
        feedback.value.show(
          "需要登录密码",
          "请填写登录密码后再测试。",
          false,
          modal.value.querySelector("[data-login]"),
        );
      else if (String(error).includes("KEY_LOCKED")) unlock(server, "", true);
      else
        feedback.value.show(
          "连接测试失败",
          String(error).replace(/^NETWORK:\s*/, ""),
        );
    } finally {
      testing.value = false;
    }
  }

  return {
    form,
    auth,
    input,
    testing,
    pasted,
    source,
    protectedKey,
    loginSecret,
    keepLogin,
    encrypted,
    keys,
    pasteKey,
    edit,
    parse,
    reset,
    submit,
    testServer,
  };
}
