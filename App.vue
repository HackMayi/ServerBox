<script setup>
import FeedbackDialog from "./FeedbackDialog.vue";
import { ref, computed, onMounted, nextTick, watch } from "vue";
import Titlebar from "./Titlebar.vue";
import Appearance from "./Appearance.vue";
import ActivityRail from "./ActivityRail.vue";
import Operations from "./Operations.vue";
import { onBeforeUnmount } from "vue";
import { useMetrics } from "./metrics.js";
import { useAlerts } from "./alerts.js";
import { hostPages } from "./navigation.js";
import Palette from "./Palette.vue";
const palette = ref();
const mode = ref("overview"),
  host = computed(() =>
    current.value?.container
      ? tabs.value.find((t) => t.id === current.value.parent)
      : current.value,
  );
const tunnelCount = computed(() =>
  tabs.value.reduce(
    (n, t) => n + (t.state === "已连接" ? t.tunnelCount || 0 : 0),
    0,
  ),
);
const showRight = computed(() => right.value && mode.value === "terminal");
const clock = ref(Date.now());
const duration = computed(() => {
  const seconds = Math.floor(
    (clock.value - (host.value?.since || clock.value)) / 1000,
  );
  return `${Math.floor(seconds / 3600)}:${String(Math.floor(seconds / 60) % 60).padStart(2, "0")}:${String(seconds % 60).padStart(2, "0")}`;
});
const tick = setInterval(async () => {
  clock.value = Date.now();
  const t = host.value;
  if (t?.state !== "已连接" || clock.value - (t.polled || 0) < 5000) return;
  t.polled = clock.value;
  t.latency = await api.Latency(t.id).catch(() => 0);
}, 1000);
onBeforeUnmount(() => clearInterval(tick));
import { logActivity } from "./activity.js";
import { labels } from "./navigation.js";
function navigate(dest) {
  if (
    hostPages.has(dest) &&
    host.value?.state === "已连接" &&
    dest !== mode.value
  )
    logActivity("打开" + labels[dest], host.value.server);
  if (["commands", "keys", "settings"].includes(dest)) {
    show(dest);
    return;
  }
  if (dest === "files") {
    if (!host.value) {
      notify("请先选择服务器");
      quick();
      return;
    }
    const t = host.value;
    select(t.id);
    t.files = true;
    return;
  }
  mode.value = dest;
  if (dest === "terminal") {
    nextTick(() => panes[selected.value]?.focus());
    return;
  }
  if (host.value && hostPages.has(dest)) host.value[dest + "Opened"] = true;
}
function restoreConfig(list, shortcuts) {
  servers.value = list || [];
  commands.value = shortcuts || [];
  localStorage.commands = JSON.stringify(commands.value);
  recent.value = recent.value.filter((id) =>
    servers.value.some((s) => s.ID === id),
  );
  filter.value = "";
  view.value = "全部";
  fold.value = [];
  notify("配置已恢复，现有会话保持不变");
}
function containerTerminal(container, name) {
  const parent = host.value;
  if (!parent || parent.state !== "已连接") return;
  const id = "exec-" + crypto.randomUUID();
  tabs.value.push({
    id,
    parent: parent.id,
    container,
    server: parent.server,
    label: name || container.slice(0, 12),
    state: "连接中",
  });
  select(id);
}
import { defineAsyncComponent } from "vue";
import { Columns2, Rows2, Grid2X2, Square, Link2 } from "lucide-vue-next";
import {
  visibleSessions,
  directoryCommand,
  bashIntegration,
} from "./workspace.js";
const Editor = defineAsyncComponent(() => import("./Editor.vue"));
const editing = ref(null),
  layout = ref("single"),
  slots = ref([]),
  grid = ref(),
  ratios = ref({ x: 50, y: 50 });
const layouts = {
  single: [Square, "单终端", 1],
  columns: [Columns2, "左右分屏", 2],
  rows: [Rows2, "上下分屏", 2],
  quad: [Grid2X2, "四宫格", 4],
};
function arrange(mode) {
  layout.value = mode;
  slots.value = visibleSessions(
    tabs.value.map((t) => t.id),
    selected.value,
    slots.value,
    layouts[mode][2],
  );
  if (mode !== "single" && slots.value.length < layouts[mode][2])
    notify("从左侧打开服务器，或点击复制会话填充分屏");
}
function resizeGrid(e, axis) {
  if (!e.target.hasPointerCapture(e.pointerId)) return;
  const r = grid.value.getBoundingClientRect();
  const value =
    axis === "x"
      ? (e.clientX - r.left) / r.width
      : (e.clientY - r.top) / r.height;
  ratios.value[axis] = Math.max(25, Math.min(75, value * 100));
}
const drag = ref(null);
function startSort(e, id) {
  if (e.button !== 0 || e.target.closest('[title="关闭标签"]')) return;
  drag.value = { id, start: e.clientX, moved: false };
  window.addEventListener("pointermove", sortTabs);
  window.addEventListener("pointerup", endSort);
  window.addEventListener("pointercancel", endSort);
}
function sortTabs(e) {
  const d = drag.value;
  if (!d || (Math.abs(e.clientX - d.start) < 6 && !d.moved)) return;
  d.moved = true;
  const bar = document.querySelector(".tabscroll");
  const r = bar.getBoundingClientRect();
  if (e.clientX < r.left + 20) bar.scrollLeft -= 18;
  if (e.clientX > r.right - 20) bar.scrollLeft += 18;
  const target = document
    .elementFromPoint(e.clientX, e.clientY)
    ?.closest(".tab");
  if (!target || target.id === d.id) return;
  const from = tabs.value.findIndex((t) => t.id === d.id),
    to = tabs.value.findIndex((t) => t.id === target.id);
  if (from < 0 || to < 0) return;
  const list = tabs.value;
  list.splice(to, 0, list.splice(from, 1)[0]);
}
function endSort() {
  window.removeEventListener("pointermove", sortTabs);
  window.removeEventListener("pointerup", endSort);
  window.removeEventListener("pointercancel", endSort);
  if (drag.value?.moved) select(drag.value.id);
  drag.value = null;
}
function fileSaved() {
  const tab = tabs.value.find((t) => t.id === editing.value?.id);
  if (tab) tab.fileRevision = (tab.fileRevision ?? 0) + 1;
  notify("已保存远程文件");
}
function changeDirectory(t, path) {
  if (t !== current.value) return;
  try {
    panes[t.id].insert(directoryCommand(path));
    notify("目录命令已填入，请在 Shell 提示符下按回车执行");
  } catch (e) {
    notify(String(e));
  }
}
function integrate() {
  panes[selected.value].insert(bashIntegration);
  notify("请在 Bash 提示符下按回车启用当前会话的目录上报");
}
import Files from "./Files.vue";
import Splitter from "./Splitter.vue";
import { Clock3, List, MoreHorizontal, Eraser } from "lucide-vue-next";
import {
  Server,
  Plus,
  Search,
  X,
  ChevronDown,
  PanelLeft,
  PanelRight,
  SquareTerminal,
  Star,
  Pencil,
  Trash2,
  FolderOpen,
  ArrowRight,
  Copy,
  RotateCw,
  Unplug,
} from "lucide-vue-next";
import Console from "./Console.vue";
import Monitor from "./Monitor.vue";
const localStorage = window.localStorage;
const api = window.go.main.App,
  servers = ref([]),
  tabs = ref([]),
  selected = ref(""),
  current = computed(() => tabs.value.find((t) => t.id === selected.value)),
  online = computed(() => current.value?.state === "已连接"),
  panes = {},
  filter = ref(""),
  search = ref(),
  left = ref(true),
  right = ref(true),
  fold = ref([]),
  error = ref(""),
  loaded = ref(false);
const modal = ref(),
  page = ref(""),
  form = ref({}),
  auth = ref("key"),
  input = ref(""),
  secret = ref(""),
  pending = ref(),
  testing = ref(false),
  feedback = ref(),
  command = ref(""),
  size = ref(Number(localStorage.size) || 17),
  commands = ref(
    JSON.parse(
      localStorage.commands || '["docker ps","docker stats","free -h","df -h"]',
    ),
  );
const pasted = ref(""),
  source = ref("path"),
  protectedKey = ref("");
const encrypted = (k) => k?.startsWith("serverbox:dpapi:v1:");
function pasteKey(event) {
  const text = event.clipboardData?.getData("text/plain") || "";
  if (!text.includes("PRIVATE KEY-----")) return;
  event.preventDefault();
  source.value = "paste";
  pasted.value = text;
  nextTick(() => modal.value.querySelector(".key-input")?.focus());
}
const keys = computed(() => [
  ...new Set(servers.value.map((s) => s.Key).filter((k) => k && !encrypted(k))),
]);
function preference(key, fallback) {
  let val = fallback;
  try {
    val = JSON.parse(localStorage.getItem(key)) ?? fallback;
  } catch {}
  const result = ref(val);
  watch(result, (v) => localStorage.setItem(key, JSON.stringify(v)));
  return result;
}
const closeToTray = ref(true),
  savingClose = ref(false);
async function changeClose(event) {
  const enabled = event.target.checked;
  savingClose.value = true;
  try {
    await api.SetCloseToTray(enabled);
    closeToTray.value = enabled;
  } catch {
    event.target.checked = closeToTray.value;
    feedback.value.show("无法保存关闭设置", "请检查配置目录权限。");
  } finally {
    savingClose.value = false;
  }
}
const recent = preference("recent", []),
  view = ref("全部"),
  menu = ref(null),
  remember = ref(false),
  autoRetry = preference("retry", true),
  autoCopy = preference("autoCopy", false),
  leftSize = preference("leftSize", 264),
  rightSize = preference("rightSize", 260),
  fileSize = preference("fileSize", 260),
  toast = ref("");
const lastSeen = preference("lastSeen", {});
useMetrics(tabs);
const { unread } = useAlerts(tabs, notify);
let toastTimer;
function notify(text) {
  toast.value = text;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => (toast.value = ""), 4000);
}
function context(e, s) {
  menu.value = {
    s,
    x: Math.min(innerWidth - 212, e.clientX),
    y: Math.min(innerHeight - 304, e.clientY),
  };
  nextTick(() => document.querySelector(".popup button")?.focus());
}
async function action(op) {
  const s = menu.value.s;
  menu.value = null;
  try {
    if (op === "open") openServer(s, true);
    if (op === "edit") edit(s);
    if (op === "remove") {
      form.value = { ...s };
      show("remove");
    }
    if (op === "favorite") {
      const list = servers.value.map((x) =>
        x.ID === s.ID ? { ...x, Favorite: !x.Favorite } : x,
      );
      await api.Save(list);
      servers.value = list;
    }
    if (op === "copy") {
      await window.runtime.ClipboardSetText(s.Host);
      notify("已复制服务器地址");
    }
    if (op === "forget") {
      await api.Forget(s);
      notify("已清除本机保存的登录凭据");
    }
    if (op === "files") {
      openServer(s);
      current.value.files = true;
    }
  } catch (e) {
    notify(String(e));
  }
}
const groups = computed(() => {
  const m = new Map();
  for (const s of [...servers.value].sort(
    (a, b) => Number(b.Favorite) - Number(a.Favorite),
  )) {
    if (
      ![s.Name, s.Group, s.User, s.Host]
        .join(" ")
        .toLowerCase()
        .includes(filter.value.trim().toLowerCase())
    )
      continue;
    if (!m.has(s.Group)) m.set(s.Group, []);
    m.get(s.Group).push(s);
  }
  if (view.value === "全部") return [...m];
  const matches = [...m.values()].flat();
  const subset =
    view.value === "收藏"
      ? matches.filter((s) => s.Favorite)
      : recent.value
          .map((id) => matches.find((s) => s.ID === id))
          .filter(Boolean);
  return subset.length ? [[view.value, subset]] : [];
});
const titles = {
  edit: "服务器配置",
  keys: "密钥管理",
  settings: "设置",
  credential: "身份验证",
  commands: "常用命令",
  remove: "删除服务器",
  close: "关闭会话",
};
function show(p) {
  page.value = p;
  secret.value = "";
  modal.value.showModal();
  nextTick(() => modal.value.querySelector("input")?.focus());
}
const loginSecret = ref(""),
  keepLogin = ref(false);
function clearLogin() {
  loginSecret.value = "";
  keepLogin.value = false;
}
watch(auth, clearLogin, { flush: "sync" });
function hide() {
  clearLogin();
  pasted.value = protectedKey.value = "";
  modal.value.close();
  secret.value = "";
  page.value = "";
  nextTick(() => panes[selected.value]?.focus());
}
function edit(s) {
  form.value = s
    ? { ...s }
    : {
        ID: crypto.randomUUID(),
        Name: "",
        Host: "",
        Port: 22,
        User: "",
        Group: "默认分组",
        Key: "",
        Favorite: false,
      };
  pasted.value = "";
  protectedKey.value = encrypted(s?.Key) ? s.Key : "";
  source.value = protectedKey.value ? "paste" : "path";
  if (protectedKey.value) form.value.Key = "";
  auth.value = !s || s.Key ? "key" : "credential";
  input.value = "";
  show("edit");
}
function parse() {
  const parts =
    input.value
      .trim()
      .match(/(?:[^\s"']+|"[^"]*"|'[^']*')+/g)
      ?.map((s) => s.replace(/["']/g, "")) || [];
  let key = "",
    port = 22,
    addr = "",
    user = "";
  if (parts.shift() !== "ssh")
    return feedback.value.show("解析失败", "请粘贴以 ssh 开头的连接命令。");
  while (parts.length) {
    const x = parts.shift();
    if (x === "-i") key = parts.shift();
    else if (x === "-p") port = Number(parts.shift());
    else if (x === "-l") user = parts.shift();
    else if (!addr && !x.startsWith("-")) addr = x;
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
async function save(list) {
  if (!loaded.value) return;
  await api.Save(list);
  for (const old of servers.value) {
    const updated = list.find((s) => s.ID === old.ID);
    if (
      !updated ||
      ["User", "Host", "Key", "Port"].some((k) => updated[k] !== old[k])
    )
      await api
        .Forget(old)
        .catch(() => notify("配置已保存，旧登录口令清理失败"));
  }
  recent.value = recent.value.filter((id) => list.some((s) => s.ID === id));
  view.value = "全部";
  servers.value = list;
  filter.value = "";
  fold.value = [];
  hide();
}
async function submit(action) {
  if (testing.value) return;
  try {
    if (page.value === "credential") {
      const { server, id, test } = pending.value;
      const pass = secret.value;
      secret.value = "";
      if (test) {
        await testServer(server, pass);
        return;
      }
      hide();
      if (id) replaceSession(id, server, pass, remember.value);
      else launch(server, pass);
      return;
    }
    if (page.value === "remove")
      return await save(servers.value.filter((s) => s.ID !== form.value.ID));
    if (page.value === "close") {
      close(pending.value.id);
      hide();
      return;
    }
    if (page.value === "commands") {
      if (command.value.trim()) {
        commands.value.push(command.value.trim());
        command.value = "";
        localStorage.commands = JSON.stringify(commands.value);
      }
      return;
    }
    if (page.value !== "edit") {
      hide();
      return;
    }
    const s = {
      ...form.value,
      Key: auth.value === "key" ? form.value.Key.trim() : "",
      Group: form.value.Group.trim() || "默认分组",
    };
    if (auth.value === "key" && source.value === "paste") {
      s.Key = protectedKey.value;
      if (pasted.value.trim()) {
        testing.value = true;
        try {
          s.Key = await api.ProtectKey(s, pasted.value);
          protectedKey.value = s.Key;
          pasted.value = "";
        } finally {
          testing.value = false;
        }
      }
      if (!s.Key) throw Error("请粘贴完整私钥");
    }
    if (!s.Name || !s.Host || !s.User || (auth.value === "key" && !s.Key))
      throw Error("请填写名称、地址、用户名并选择认证方式");
    const pass = s.Key ? "" : loginSecret.value;
    const persist = !!pass && keepLogin.value;
    if (action === "test") return await testServer(s, pass);
    const list = servers.value.slice(),
      i = list.findIndex((x) => x.ID === s.ID);
    if (i < 0) list.push(s);
    else list[i] = s;
    testing.value = true;
    try {
      await save(list);
      if (action === "connect") launch(s, pass, persist);
      else if (persist)
        await api
          .RememberLogin(s, pass)
          .catch(() =>
            notify("服务器已保存，但密码加密保存失败，请重新编辑。"),
          );
    } finally {
      testing.value = false;
    }
  } catch (e) {
    feedback.value.show(
      action === "test" ? "连接测试失败" : "操作失败",
      String(e),
    );
  }
}
async function testServer(server, pass) {
  testing.value = true;
  try {
    if (!server.Key) await api.Open("", server, pass, false);
    else await api.Connect("", server, pass, 80, 24);
    if (page.value === "credential") show("edit");
    feedback.value.show(
      "连接测试成功",
      `${server.Name} 已通过 SSH 身份验证。`,
      true,
    );
  } catch (e) {
    if (String(e).includes("NEED_SECRET")) {
      feedback.value.show(
        "需要登录密码",
        "请填写登录密码后再测试。",
        false,
        modal.value.querySelector("[data-login]"),
      );
    } else if (String(e).includes("KEY_LOCKED")) unlock(server, "", true);
    else
      feedback.value.show(
        "连接测试失败",
        String(e).replace(/^NETWORK:\s*/, ""),
      );
  } finally {
    testing.value = false;
  }
}
function unlock(server, id = "", test = false) {
  if (!test && (modal.value.open || id !== selected.value)) return;
  remember.value = false;
  pending.value = { server, id, test };
  show("credential");
}
function openServer(s, duplicate = false) {
  const found = tabs.value.find(
    (t) =>
      !t.container &&
      t.server.ID === s.ID &&
      ["Host", "Port", "User", "Key"].every((k) => t.server[k] === s[k]),
  );
  if (found && !duplicate) {
    select(found.id);
    return;
  }
  launch(s, "");
}
function launch(s, pass, remember = false) {
  const id = crypto.randomUUID();
  tabs.value.push({
    id,
    server: { ...s },
    state: "连接中",
    secret: pass,
    remember,
  });
  select(id);
}
function select(id) {
  mode.value = "terminal";
  if (
    !slots.value.includes(id) &&
    slots.value.length === layouts[layout.value][2]
  )
    slots.value = slots.value.map((old) => (old === selected.value ? id : old));
  selected.value = id;
  slots.value = visibleSessions(
    tabs.value.map((t) => t.id),
    id,
    slots.value,
    layouts[layout.value][2],
  );
  nextTick(() => {
    panes[id]?.focus();
    document
      .getElementById(id)
      ?.scrollIntoView({ block: "nearest", inline: "nearest" });
  });
}
function requestClose(t) {
  if (t.state === "已连接") {
    pending.value = t;
    show("close");
  } else close(t.id);
}
function close(id) {
  for (const child of tabs.value.filter((t) => t.parent === id))
    close(child.id);
  const i = tabs.value.findIndex((t) => t.id === id);
  if (i < 0) return;
  if (!tabs.value[i].container) logActivity("关闭会话", tabs.value[i].server);
  clearTimeout(tabs.value[i].timer);
  tabs.value.splice(i, 1);
  if (selected.value === id)
    select(
      slots.value.find((other) => other !== id) ||
        tabs.value[Math.max(0, i - 1)]?.id ||
        "",
    );
  slots.value = visibleSessions(
    tabs.value.map((t) => t.id),
    selected.value,
    slots.value,
    layouts[layout.value][2],
  );
}
function sessionStatus(t, state) {
  clearTimeout(t.timer);
  t.state = state;
  if (t.container) return;
  if (state === "已连接") {
    logActivity("SSH 已连接", t.server);
    t.since = clock.value;
    lastSeen.value = { ...lastSeen.value, [t.server.ID]: Date.now() };
    recent.value = [
      t.server.ID,
      ...recent.value.filter((id) => id !== t.server.ID),
    ].slice(0, 15);
    t.timer = setTimeout(() => (t.attempt = 0), 30000);
    return;
  }
  if (!state.startsWith("NETWORK:")) return;
  const tries = t.attempt || 0;
  if (!autoRetry.value || tries >= 3) {
    t.state = "网络中断 · " + state.slice(8);
    return;
  }
  const delay = [2, 5, 10][tries];
  t.state = `网络中断，${delay} 秒后重连（${tries + 1}/3）`;
  t.timer = setTimeout(() => {
    if (autoRetry.value) replaceSession(t.id, t.server, "", false, tries + 1);
    else t.state = "已断开";
  }, delay * 1000);
}
function replaceSession(old, server, secret, remember = false, attempt = 0) {
  const i = tabs.value.findIndex((t) => t.id === old);
  if (i < 0) return;
  const id = crypto.randomUUID();
  const previous = tabs.value[i];
  clearTimeout(previous.timer);
  tabs.value[i] = {
    id,
    server,
    state: "连接中",
    secret,
    remember,
    attempt,
    files: previous.files,
    tunnelsOpened: previous.tunnelsOpened,
    dockerOpened: previous.dockerOpened,
    logsOpened: previous.logsOpened,
    logTarget: previous.logTarget,
  };
  slots.value = slots.value.map((x) => (x === old ? id : x));
  for (const child of tabs.value.filter((t) => t.parent === old))
    child.parent = id;
  if (selected.value === old) {
    const previousMode = mode.value;
    select(id);
    if (previousMode !== "terminal") navigate(previousMode);
  }
}
function retry(t) {
  if (t.container) {
    const parent = tabs.value.find((p) => p.id === t.parent);
    if (parent?.state !== "已连接") return notify("请先重新连接主机");
    const old = t.id;
    select(t.parent);
    containerTerminal(t.container, t.label);
    close(old);
    return;
  }
  if (t.server.Key && t.state !== "等待解锁")
    replaceSession(t.id, t.server, "");
  else unlock(t.server, t.id);
}
function quick() {
  left.value = true;
  view.value = "全部";
  nextTick(() => search.value.select());
}
function duplicate() {
  const t = current.value;
  if (!t) return;
  if (t.container) containerTerminal(t.container, t.label);
  else openServer(t.server, true);
}
function shortcut(e) {
  if (document.querySelector("dialog[open]") || !e.ctrlKey) return;
  if (e.shiftKey && e.code === "KeyP") palette.value.open();
  else if (e.shiftKey && e.code === "KeyT" && current.value) {
    if (!e.repeat) duplicate();
  } else if (e.shiftKey && e.code === "KeyW" && current.value) {
    if (!e.repeat) requestClose(current.value);
  } else if (e.code === "KeyK") quick();
  else if (e.code === "Tab" && tabs.value.length)
    select(
      tabs.value[(tabs.value.indexOf(current.value) + 1) % tabs.value.length]
        .id,
    );
  else if (e.shiftKey && e.code === "KeyN" && loaded.value) edit();
  else return;
  e.preventDefault();
  e.stopPropagation();
}
onMounted(async () => {
  window.addEventListener("keydown", shortcut, true);
  closeToTray.value = await api.CloseToTray();
  try {
    servers.value = (await api.Servers()) || [];
    loaded.value = true;
  } catch (e) {
    error.value = "无法加载服务器配置 · " + e;
  }
});
</script>
<template>
  <Titlebar :close-to-tray="closeToTray" />
  <Palette
    ref="palette"
    :servers="servers"
    :tabs="tabs"
    :current="current"
    :loaded="loaded"
    @connect="openServer"
    @select="select"
    @navigate="navigate"
    @add="edit()"
    @duplicate="duplicate"
    @close-tab="requestClose(current)"
  />
  <main @pointerdown="menu = null" @contextmenu.prevent>
    <ActivityRail
      :mode="mode"
      :files="current?.files"
      :count="tunnelCount"
      :unread="unread"
      @navigate="navigate"
    />
    <aside v-show="left" :style="{ width: leftSize + 'px' }">
      <div class="sidehead">
        <h3>
          服务器<button
            class="add"
            title="添加服务器"
            :disabled="!loaded"
            @click="edit()"
          >
            <Plus />
          </button>
        </h3>
        <label class="search row"
          ><Search /><input
            ref="search"
            v-model="filter"
            placeholder="搜索服务器"
            @keydown.enter="groups[0] && openServer(groups[0][1][0])"
          /><kbd>Ctrl K</kbd></label
        >
      </div>
      <div class="switches">
        <button
          v-for="(icon, name) in { 全部: List, 收藏: Star, 最近: Clock3 }"
          :key="name"
          :class="{ chosen: view === name }"
          @click="
            view = name;
            fold = [];
          "
        >
          <component :is="icon" />{{ name }}
        </button>
      </div>
      <div class="list">
        <div v-for="[name, items] in groups" :key="name">
          <button
            class="group"
            @click="
              fold = fold.includes(name)
                ? fold.filter((n) => n !== name)
                : [...fold, name]
            "
          >
            <ChevronDown
              :style="{ rotate: fold.includes(name) ? '-90deg' : '' }"
            />{{ name }}<small>{{ items.length }}</small></button
          ><template v-if="!fold.includes(name) || filter"
            ><div
              v-for="s in items"
              :key="s.ID"
              class="server"
              :class="{ selected: s.ID === current?.server.ID }"
            >
              <button
                class="target"
                @click="openServer(s)"
                @contextmenu.prevent="context($event, s)"
              >
                <Server /><span
                  ><b>{{ s.Name }} <Star v-if="s.Favorite" class="fav" /></b
                  ><code>{{ s.User }}@{{ s.Host }}</code></span
                ><i
                  :class="{
                    live: tabs.some(
                      (t) => t.server.ID === s.ID && t.state === '已连接',
                    ),
                  }"
                /></button
              ><button
                class="edit"
                title="更多操作"
                @click="context($event, s)"
              >
                <MoreHorizontal />
              </button></div
          ></template>
        </div>
        <small v-if="!groups.length">{{
          filter
            ? "未找到匹配的服务器"
            : view === "最近"
              ? "连接成功后会显示在这里"
              : view === "收藏"
                ? "右键服务器即可收藏"
                : "尚未添加服务器"
        }}</small>
      </div>
      <div class="inventory">
        <Server />{{ servers.length }} 台主机
        <small
          >{{
            tabs.filter((t) => !t.container && t.state === "已连接").length
          }}
          个活动连接</small
        >
      </div>
    </aside>
    <Splitter v-if="left" v-model="leftSize" side="left" />
    <article>
      <div class="tabs">
        <button title="切换服务器列表" @click="left = !left">
          <PanelLeft />
        </button>
        <button
          class="find-action"
          title="全局命令面板 Ctrl+Shift+P"
          @click="palette.open()"
        >
          <Search /><span v-if="!tabs.length">搜索功能或服务器</span
          ><kbd v-if="!tabs.length">Ctrl Shift P</kbd>
        </button>
        <div class="tabscroll">
          <div
            v-for="t in tabs"
            :id="t.id"
            :key="t.id"
            class="tab"
            :class="{
              active: t === current,
              sorting: drag?.moved && drag.id === t.id,
            }"
            @pointerdown="startSort($event, t.id)"
          >
            <button @click="select(t.id)">
              <i :class="{ live: t.state === '已连接' }" />{{
                t.label ? "容器 · " + t.label : t.server.Name
              }}</button
            ><button title="关闭标签" @click="requestClose(t)"><X /></button>
          </div>
        </div>
        <button title="选择服务器 · Ctrl K" @click="quick"><Plus /></button
        ><button v-if="current" title="新建独立会话" @click="duplicate">
          <Copy /></button
        ><button
          v-if="mode === 'terminal'"
          title="切换状态面板"
          @click="right = !right"
        >
          <PanelRight />
        </button>
      </div>
      <Operations
        :last-seen="lastSeen"
        :recent="recent"
        :unread="unread"
        :error="error"
        @connect="openServer"
        @select="select"
        @edit="edit"
        :mode="mode"
        :host="host"
        :tabs="tabs"
        :commands="commands"
        :servers="servers"
        :loaded="loaded"
        @restored="restoreConfig"
        @navigate="navigate"
        @shell="containerTerminal"
        @quick="quick"
        @add="edit()"
      />
      <div v-show="mode === 'terminal'" class="terminal-workspace">
        <div v-if="!current" class="welcome">
          <SquareTerminal />
          <h1>连接服务器</h1>
          <p>
            {{
              error ||
              (servers.length
                ? "选择左侧服务器，或按 Ctrl K 搜索"
                : "选择私钥文件或粘贴私钥，保存后点击名称即可连接。")
            }}
          </p>
          <button class="primary" :disabled="!loaded" @click="edit()">
            <Plus />添加服务器</button
          ><small v-if="!servers.length">支持粘贴 SSH 命令自动填写</small>
        </div>
        <template v-else
          ><div class="meta">
            <span :class="{ prod: /生产|prod/i.test(current.server.Group) }">{{
              current.container
                ? "容器 · " + current.label
                : current.server.Group
            }}</span><code
              >{{ current.server.User }}@{{ current.server.Host }} :
              {{ current.server.Port }}</code
            >
            <div class="layouts">
              <button
                v-for="([icon, label], key) in layouts"
                :key="key"
                :title="label"
                :aria-label="label"
                :class="{ chosen: layout === key }"
                @click="arrange(key)"
              >
                <component :is="icon" />
              </button>
            </div>
            <button
              v-if="current.files && online"
              title="填入 Bash 目录联动命令（仅本次会话）"
              @click="integrate"
            >
              <Link2 /></button
            ><button
              v-if="!current.container"
              title="远程文件 · SFTP"
              :class="{ chosen: current.files }"
              @click="current.files = !current.files"
            >
              <FolderOpen />文件</button
            ><button title="搜索终端" @click="panes[selected].showFind()">
              <Search /></button
            ><button
              v-if="online"
              title="断开连接"
              @click="
                panes[selected].stop();
                current.state = '已断开';
              "
            >
              <Unplug />
            </button></div
        ></template>
        <div
          ref="grid"
          v-show="current"
          class="term-grid"
          :class="layout"
          :style="{ '--col': ratios.x + '%', '--row': ratios.y + '%' }"
        >
          <div
            v-for="t in tabs"
            v-show="slots.includes(t.id)"
            :key="t.id"
            class="pane"
            :class="{ focused: t === current }"
            :style="{ order: slots.indexOf(t.id) }"
            @pointerdown.capture="t !== current && select(t.id)"
            @focusin="t !== current && slots.includes(t.id) && select(t.id)"
          >
            <button
              v-if="layout !== 'single'"
              class="pane-title"
              @dblclick="arrange('single')"
            >
              <i :class="{ live: t.state === '已连接' }" />{{ t.server.Name }} ·
              {{ t.server.User }}@{{ t.server.Host }}
            </button>
            <div class="terminal-area">
              <Console
                :auto-copy="autoCopy"
                @cwd="(path) => (t.cwd = path)"
                @notify="notify"
                @zoom="
                  (n) => {
                    size = Math.max(12, Math.min(26, size + n));
                    localStorage.size = size;
                  }
                "
                :ref="(v) => (panes[t.id] = v)"
                :tab="t"
                :active="mode === 'terminal' && t === current"
                :size="size"
                @status="(s) => sessionStatus(t, s)"
                @unlock="unlock(t.server, t.id)"
              />
              <div v-if="t.state !== '已连接'" class="notice">
                {{ t.state
                }}<button v-if="t.state !== '连接中'" @click="retry(t)">
                  <RotateCw />重新连接</button
                ><button
                  v-if="t.state.startsWith('网络中断，')"
                  @click="sessionStatus(t, '已断开')"
                >
                  取消重连
                </button>
              </div>
            </div>
          </div>
          <button
            v-for="n in layouts[layout][2] - slots.length"
            :key="'empty' + n"
            class="empty-slot"
            :style="{ order: 5 }"
            @click="duplicate"
          >
            <Plus />复制当前会话
          </button>
          <div
            v-for="axis in layout === 'quad'
              ? ['x', 'y']
              : layout === 'single'
                ? []
                : [layout === 'columns' ? 'x' : 'y']"
            :key="axis"
            class="grid-handle"
            :class="axis"
            @pointerdown.prevent="
              $event.target.setPointerCapture($event.pointerId)
            "
            @pointermove="resizeGrid($event, axis)"
            @dblclick="ratios[axis] = 50"
          />
        </div>
        <Splitter v-if="current?.files" v-model="fileSize" side="bottom" />
        <template v-for="t in tabs" :key="'files' + t.id">
          <div
            v-if="t.files !== undefined"
            v-show="t === current && t.files"
            class="file-area"
            :style="{ height: fileSize + 'px' }"
          >
            <Files
              :id="t.id"
              :active="mode === 'terminal' && t === current && t.files"
              :online="t.state === '已连接'"
              :cwd="t.cwd"
              :revision="t.fileRevision"
              @cd="(path) => changeDirectory(t, path)"
              @edit="(path) => (editing = { id: t.id, path })"
              @count="t.transferCount = $event"
              @close="t.files = false"
            />
          </div>
        </template>
        <Editor
          v-if="editing"
          :id="editing.id"
          :path="editing.path"
          @close="editing = null"
          @saved="fileSaved"
        />
      </div>
    </article>
    <Splitter v-if="showRight" v-model="rightSize" side="right" />
    <aside v-if="showRight" class="right" :style="{ width: rightSize + 'px' }">
      <Monitor :id="host?.state === '已连接' ? host.id : ''" />
      <section>
        <h3>
          常用命令<button title="管理常用命令" @click="show('commands')">
            <Plus />
          </button>
        </h3>
        <button
          class="cmd"
          v-for="(c, i) in commands"
          :key="i"
          :disabled="!online"
          title="填入终端，按回车执行"
          @click="panes[selected].insert(c)"
        >
          <code>{{ c }}</code><ArrowRight /></button
        ><small>填入终端后按回车执行</small>
      </section>
    </aside>
  </main>
  <div
    v-if="menu"
    class="popup"
    :style="{ top: menu.y + 'px', left: menu.x + 'px' }"
    @keydown.esc="menu = null"
    @focusout="
      !$event.currentTarget.contains($event.relatedTarget) && (menu = null)
    "
  >
    <button @click="action('open')"><SquareTerminal />新建独立会话</button>
    <button @click="action('files')"><FolderOpen />打开远程文件</button>
    <button @click="action('favorite')">
      <Star />{{ menu.s.Favorite ? "取消收藏" : "添加收藏" }}
    </button>
    <button @click="action('copy')"><Copy />复制地址</button>
    <button @click="action('edit')"><Pencil />编辑服务器</button>
    <button @click="action('forget')"><Eraser />清除保存的凭据</button>
    <button class="danger" @click="action('remove')"><Trash2 />删除配置</button>
  </div>
  <div v-if="toast" role="status" class="toast">{{ toast }}</div>
  <footer>
    <i :class="{ live: online }" />{{
      online ? "已连接" : current ? "未连接" : "就绪"
    }}<code>{{ current?.server.Name }}</code
    ><code v-if="online" class="cwd">{{ current.cwd }}</code
    ><button v-if="tunnelCount" @click="navigate('tunnels')">
      隧道 {{ tunnelCount }}</button
    ><code v-if="host?.state === '已连接'"
      >{{ host.latency ? host.latency + " ms · " : "" }}{{ duration }}</code
    ><code>SSH　 UTF-8　 {{ size }} px</code>
  </footer>
  <dialog ref="modal" @cancel.prevent="!testing && hide()">
    <form @submit.prevent="submit($event.submitter?.value)">
      <h3>
        {{ titles[page]
        }}<button type="button" :disabled="testing" @click="hide"><X /></button>
      </h3>
      <template v-if="page === 'edit'"
        ><div class="row">
          <input
            v-model="input"
            placeholder="粘贴 ssh -i 路径 用户名@地址"
          /><button type="button" @click="parse">解析</button>
        </div>
        <div class="pair">
          <label>服务器名称<input required v-model.trim="form.Name" /></label
          ><label
            >分组<input list="groups" v-model="form.Group" /><datalist
              id="groups"
            >
              <option
                v-for="g in [
                  '生产环境',
                  '测试环境',
                  '海外节点',
                  ...new Set(servers.map((s) => s.Group)),
                ]"
              >
                {{ g }}
              </option>
            </datalist></label
          >
        </div>
        <div class="pair">
          <label>地址或域名<input required v-model.trim="form.Host" /></label
          ><label
            >端口<input
              type="number"
              required
              min="1"
              max="65535"
              v-model.number="form.Port"
          /></label>
        </div>
        <div class="pair">
          <label>用户名<input required v-model.trim="form.User" /></label
          ><label
            >认证方式<select v-model="auth">
              <option value="key">SSH 私钥</option>
              <option value="credential">密码登录</option>
            </select></label
          >
        </div>
        <div v-if="auth === 'key'" class="key-source">
          <div class="row">
            <button
              type="button"
              :aria-pressed="source === 'path'"
              @click="source = 'path'"
            >
              私钥路径</button
            ><button
              type="button"
              :aria-pressed="source === 'paste'"
              @click="source = 'paste'"
            >
              粘贴私钥
            </button>
          </div>
          <template v-if="source === 'paste'">
            <textarea
              class="key-input"
              aria-label="私钥内容"
              v-model="pasted"
              :required="!protectedKey"
              :disabled="testing"
              autocomplete="off"
              spellcheck="false"
              autocorrect="off"
              autocapitalize="off"
              :placeholder="
                protectedKey
                  ? '已加密，留空沿用，粘贴新私钥可替换'
                  : '粘贴完整的 OpenSSH 或 PEM 私钥，包含 BEGIN 和 END 行'
              "
            ></textarea>
            <small
              >使用 Windows
              当前账户加密保存，备份不包含私钥。更换地址、端口或用户名后请重新粘贴。</small
            ></template
          >
          <label v-else>
            <div class="row">
              <input
                list="keys"
                aria-label="私钥路径"
                @paste="pasteKey"
                required
                v-model="form.Key"
                placeholder="选择本机文件或已用密钥"
              /><datalist id="keys">
                <option v-for="k in keys">{{ k }}</option></datalist
              ><button
                type="button"
                @click="
                  async () => {
                    form.Key = (await api.PickKey()) || form.Key;
                  }
                "
              >
                <FolderOpen />选择
              </button>
            </div></label
          >
        </div>
        <div v-else class="key-source">
          <label
            >登录密码<input
              data-login
              :type="'pass' + 'word'"
              v-model="loginSecret"
              autocomplete="off"
              :disabled="testing"
              placeholder="留空使用已保存密码，或在连接时输入"
          /></label>
          <label class="check"
            ><input
              type="checkbox"
              v-model="keepLogin"
              :disabled="testing || !loginSecret"
            />在此 Windows 账户下加密记住密码</label
          >
          <small>{{
            !loginSecret
              ? "可右键服务器清除已保存的凭据。"
              : keepLogin
                ? "保存时加密存储。选择「保存并连接」时，认证成功后才记住密码。"
                : "仅用于测试或本次连接。单独保存不会更新密码。"
          }}</small>
        </div>
        <label class="check"
          ><input type="checkbox" v-model="form.Favorite" />组内置顶</label
        >
        <div class="row actions">
          <button
            type="button"
            v-if="servers.some((s) => s.ID === form.ID)"
            class="danger"
            @click="show('remove')"
          >
            <Trash2 /></button
          ><button value="test" :disabled="testing">
            {{ testing ? "测试中…" : "测试连接" }}</button
          ><button value="save" :disabled="testing">保存</button
          ><button class="primary" value="connect" :disabled="testing">
            保存并连接
          </button>
        </div></template
      >
      <template v-if="page === 'credential'"
        ><label
          >{{ pending.server.Name }} ·
          {{ pending.server.Key ? "私钥解锁口令" : "登录密码"
          }}<input
            required
            :type="'pass' + 'word'"
            autocomplete="off"
            v-model="secret" /></label
        ><label class="check" v-if="!pending.test"
          ><input type="checkbox" v-model="remember" />在此 Windows
          账户下加密记住凭据</label
        ><small>{{
          remember ? "认证成功后保存，可右键服务器清除。" : "仅用于本次连接。"
        }}</small
        ><button class="primary" :disabled="testing">确认</button></template
      >
      <template v-if="page === 'keys'"
        ><small
          >点击服务器名称可以更换密钥。粘贴的私钥已加密，不显示正文。</small
        >
        <p v-if="!servers.some((s) => s.Key)">尚未关联密钥</p>
        <div v-for="s in servers.filter((s) => encrypted(s.Key))" :key="s.ID">
          已加密私钥
          <button type="button" @click="edit(s)">{{ s.Name }}</button>
        </div>
        <div v-for="k in keys">
          <code>{{ k }}</code><button
            type="button"
            v-for="s in servers.filter((s) => s.Key === k)"
            @click="edit(s)"
          >
            {{ s.Name }} <Pencil />
          </button></div
      ></template>
      <template v-if="page === 'settings'">
        <Appearance />
        <div class="key-source">
          <label class="check"
            ><input
              type="checkbox"
              :checked="closeToTray"
              :disabled="savingClose"
              @change="changeClose"
            />点击 × 时隐藏到系统托盘</label
          ><small>{{
            closeToTray
              ? "SSH 会话将保持连接。单击托盘图标恢复窗口，右键可退出。"
              : "点击 × 退出程序。有活动连接时会先询问确认。"
          }}</small>
        </div>
        <label
          >终端字号 · {{ size }} px<input
            type="range"
            min="12"
            max="26"
            v-model.number="size"
            @input="
              (e) => {
                localStorage.size = e.target.value;
              }
            " /></label
        ><label class="check"
          ><input
            type="checkbox"
            v-model="autoRetry"
          />网络中断自动重连（最多三次）</label
        ><label class="check"
          ><input
            type="checkbox"
            v-model="autoCopy"
          />选中终端文字后自动复制</label
        ><button
          type="button"
          @click="
            recent = [];
            feedback.show(
              '最近连接记录已清空',
              '已保存的服务器配置不受影响。',
              true,
            );
          "
        >
          清空最近连接</button
        ><small>右键粘贴 · Ctrl + 滚轮调整字号</small
        ><small
          >快捷键　Ctrl K 搜索服务器　Ctrl Shift N 新建服务器</small
        ></template
      >
      <template v-if="page === 'commands'"
        ><div v-for="(c, i) in commands" class="row">
          <code>{{ c }}</code><button
            type="button"
            @click="
              commands.splice(i, 1);
              localStorage.commands = JSON.stringify(commands);
            "
          >
            <Trash2 />
          </button>
        </div>
        <div class="row">
          <input v-model="command" placeholder="输入单行命令" /><button
            class="primary"
          >
            添加
          </button>
        </div></template
      >
      <template v-if="page === 'remove' || page === 'close'"
        ><p>
          {{
            page === "remove"
              ? `删除 ${form.Name} 的连接配置？本机密钥文件会保留。`
              : pending.container
                ? `关闭 ${pending.label} 的容器终端？主机连接将保留。`
                : `关闭 ${pending.server.Name} 的 SSH 连接？关联的容器终端和隧道也会断开。`
          }}
        </p>
        <button class="danger">确认</button></template
      >
    </form>
  </dialog>
  <FeedbackDialog ref="feedback" />
</template>
