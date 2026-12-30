import { api as bridgeApi } from "../bridge/client.ts";
import FeedbackDialog from "../shared/components/FeedbackDialog.vue";
import {
  groupServers,
  renameGroup,
  serverGroup,
} from "../features/servers/groupServers.js";
import { ref, computed, onMounted, nextTick } from "vue";
import { onBeforeUnmount, defineAsyncComponent } from "vue";
import { useServerForm } from "../features/servers/useServerForm.js";
import { useSessions } from "../features/terminal/useSessions.js";
import Titlebar from "../layouts/Titlebar.vue";
import Appearance from "../features/settings/Appearance.vue";
import ActivityRail from "../layouts/ActivityRail.vue";
import Operations from "../layouts/Operations.vue";
import { useMetrics } from "../features/monitoring/metrics.js";
import { useAlerts } from "../features/alerts/alerts.js";
import { hostPages } from "../layouts/navigation.js";
import Palette from "../layouts/Palette.vue";
import { logActivity } from "../composables/activity.js";
import { labels } from "../layouts/navigation.js";
import {
  visibleSessions,
  directoryCommand,
  bashIntegration,
} from "../features/terminal/workspace.js";
import Files from "../features/files/Files.vue";
import Splitter from "../shared/components/Splitter.vue";
import { Columns2, Rows2, Grid2X2, Square, Link2 } from "lucide-vue-next";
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
const Console = defineAsyncComponent(
  () => import("../features/terminal/Console.vue"),
);
import Monitor from "../features/monitoring/Monitor.vue";
import { storeToRefs } from "pinia";
import { useSessionStore } from "../stores/session.ts";
import { useWorkspaceStore } from "../stores/workspace.ts";
import { useSettingsStore } from "../stores/settings.ts";
import {
  sessionCode,
  sessionText,
  isConnected,
  isInterrupted,
} from "../features/terminal/sessionState.ts";
export function useWorkspace() {
  const palette = ref();
  const host = computed(() =>
    current.value?.container
      ? tabs.value.find((t) => t.id === current.value.parent)
      : current.value,
  );
  const tunnelCount = computed(() =>
    tabs.value.reduce(
      (n, t) => n + (isConnected(t.state) ? t.tunnelCount || 0 : 0),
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
    if (!isConnected(t?.state) || clock.value - (t.polled || 0) < 5000) return;
    t.polled = clock.value;
    t.latency = await api.Latency(t.id).catch(() => 0);
  }, 1000);
  let unsubscribeUpdates;
  onBeforeUnmount(() => {
    unsubscribeUpdates?.();
    clearInterval(tick);
    clearTimeout(toastTimer);
    endSort();
    window.removeEventListener("keydown", shortcut, true);
  });
  function navigate(dest) {
    if (
      hostPages.has(dest) &&
      isConnected(host.value?.state) &&
      dest !== mode.value
    )
      logActivity("打开" + labels[dest], host.value.server);
    if (["commands", "keys", "settings"].includes(dest)) {
      show(dest);
      return;
    }
    if (dest === "files") {
      if (!host.value) {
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
  }
  function containerTerminal(container, name) {
    const parent = host.value;
    if (!parent || !isConnected(parent.state)) return;
    const id = "exec-" + crypto.randomUUID();
    tabs.value.push({
      id,
      parent: parent.id,
      container,
      server: parent.server,
      label: name || container.slice(0, 12),
      state: sessionText("connecting"),
    });
    select(id);
  }
  const Editor = defineAsyncComponent(
    () => import("../features/files/Editor.vue"),
  );
  const editing = ref(null),
    grid = ref();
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
    notify("已保存远程文件", true);
  }
  function changeDirectory(t, path) {
    if (t !== current.value) return;
    try {
      panes[t.id].insert(directoryCommand(path));
      notify("目录命令已填入，请在 Shell 提示符下按回车执行", true);
    } catch (e) {
      notify(String(e));
    }
  }
  function integrate() {
    panes[selected.value].insert(bashIntegration);
    notify("请在 Bash 提示符下按回车启用当前会话的目录上报", true);
  }
  const localStorage = window.localStorage;
  const api = bridgeApi;
  const { servers, tabs, selected } = storeToRefs(useSessionStore());
  const { mode, layout, slots, ratios, left, right } =
    storeToRefs(useWorkspaceStore());
  const {
    size,
    commands,
    recent,
    autoRetry,
    autoCopy,
    confirmSessionClose,
    leftSize,
    rightSize,
    fileSize,
    lastSeen,
  } = storeToRefs(useSettingsStore());
  const current = computed(() =>
      tabs.value.find((t) => t.id === selected.value),
    ),
    online = computed(() => isConnected(current.value?.state)),
    panes = {},
    filter = ref(""),
    search = ref(),
    fold = ref([]),
    error = ref(""),
    loaded = ref(false);
  const modal = ref(),
    page = ref(""),
    secret = ref(""),
    pending = ref(),
    skipCloseConfirmation = ref(false),
    feedback = ref(),
    command = ref("");
  const sessions = useSessions({
    sessions: { tabs, selected, panes },
    workspace: { mode, layout, slots, layouts },
    settings: { lastSeen, recent, autoRetry, confirmSessionClose },
    pending,
    clock,
    handlers: { show, navigate, containerTerminal, unlock, notify },
  });
  const { openServer, launch, select, requestClose, close, replaceSession } =
    sessions;
  const {
    form,
    auth,
    input,
    testing,
    pasted,
    source,
    protectedKey,
    encrypted,
    pasteKey,
    keys,
    loginSecret,
    keepLogin,
    edit,
    parse,
    reset: resetServerForm,
    submit: submitServerForm,
    testServer,
  } = useServerForm({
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
  });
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
  const view = ref("全部"),
    menu = ref(null),
    remember = ref(false),
    toast = ref("");
  useMetrics(tabs);
  function notify(text, success = false) {
    feedback.value.show(success ? "操作成功" : "操作提示", text, success);
  }
  const { unread } = useAlerts(tabs, toastNotice);
  let toastTimer;
  function toastNotice(text) {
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
  function groupContext(e, name) {
    if (view.value !== "全部") return;
    menu.value = {
      group: name,
      x: Math.min(innerWidth - 212, e.clientX),
      y: Math.min(innerHeight - 80, e.clientY),
    };
    nextTick(() => document.querySelector(".popup button")?.focus());
  }
  function beginRenameGroup() {
    const name = menu.value?.group;
    menu.value = null;
    if (!name || !loaded.value) return;
    form.value = { Group: name };
    pending.value = { group: name };
    show("renameGroup");
  }
  async function applyRenameGroup() {
    const from = pending.value?.group;
    const to = form.value.Group?.trim() || "默认分组";
    if (!from || to === from) {
      hide();
      return;
    }
    const list = renameGroup(servers.value, from, to);
    await api.Save(list);
    servers.value = list;
    for (const tab of tabs.value) {
      if (tab.server && serverGroup(tab.server) === from)
        tab.server = { ...tab.server, Group: to };
    }
    hide();
    notify("分组已重命名", true);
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
        notify("已复制服务器地址", true);
      }
      if (op === "forget") {
        await api.Forget(s);
        notify("已清除本机保存的登录凭据", true);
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
    const grouped = groupServers(servers.value, filter.value);
    if (view.value === "全部") return grouped;
    const matches = grouped.flatMap(([, items]) => items);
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
    renameGroup: "修改分组名称",
  };
  function show(p) {
    if (p === "close") skipCloseConfirmation.value = false;
    page.value = p;
    secret.value = "";
    modal.value.showModal();
    nextTick(() => modal.value.querySelector("input")?.focus());
  }
  function hide() {
    resetServerForm();
    modal.value.close();
    secret.value = "";
    page.value = "";
    nextTick(() => panes[selected.value]?.focus());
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
      if (page.value === "renameGroup") return await applyRenameGroup();
      if (page.value === "remove")
        return await save(servers.value.filter((s) => s.ID !== form.value.ID));
      if (page.value === "close") {
        if (skipCloseConfirmation.value) confirmSessionClose.value = false;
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
      await submitServerForm(action);
    } catch (e) {
      feedback.value.show(
        action === "test" ? "连接测试失败" : "操作失败",
        String(e),
      );
    }
  }
  function unlock(server, id = "", test = false) {
    if (!test && (modal.value.open || id !== selected.value)) return;
    remember.value = false;
    pending.value = { server, id, test };
    show("credential");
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
    unsubscribeUpdates = window.runtime?.EventsOn?.(
      "product:update",
      ({ update }) => {
        if (update?.available)
          toastNotice(`发现 ServerBox v${update.version}，可在设置中更新`);
      },
    );
    closeToTray.value = await api.CloseToTray();
    try {
      servers.value = (await api.Servers()) || [];
      loaded.value = true;
      const team = await api.GatewayStatus().catch(() => null);
      if (team?.profile?.role === "member") {
        servers.value =
          (await api.GatewaySyncServers().catch(() => null)) || servers.value;
      }
    } catch (e) {
      error.value = "无法加载服务器配置 · " + e;
    }
  });
  return {
    FeedbackDialog,
    ref,
    Titlebar,
    Appearance,
    ActivityRail,
    Operations,
    Palette,
    Link2,
    Files,
    Splitter,
    Clock3,
    List,
    MoreHorizontal,
    Eraser,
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
    Console,
    Monitor,
    palette,
    mode,
    host,
    tunnelCount,
    showRight,
    duration,
    navigate,
    restoreConfig,
    containerTerminal,
    Editor,
    editing,
    layout,
    slots,
    grid,
    ratios,
    layouts,
    arrange,
    resizeGrid,
    drag,
    startSort,
    fileSaved,
    changeDirectory,
    integrate,
    localStorage,
    api,
    servers,
    tabs,
    selected,
    current,
    online,
    panes,
    filter,
    search,
    left,
    right,
    fold,
    error,
    loaded,
    modal,
    page,
    form,
    auth,
    input,
    secret,
    pending,
    skipCloseConfirmation,
    testing,
    feedback,
    command,
    size,
    commands,
    pasted,
    source,
    protectedKey,
    encrypted,
    pasteKey,
    keys,
    closeToTray,
    savingClose,
    changeClose,
    recent,
    view,
    menu,
    remember,
    autoRetry,
    autoCopy,
    confirmSessionClose,
    leftSize,
    rightSize,
    fileSize,
    toast,
    lastSeen,
    unread,
    notify,
    context,
    groupContext,
    beginRenameGroup,
    action,
    groups,
    titles,
    show,
    loginSecret,
    keepLogin,
    hide,
    edit,
    parse,
    save,
    submit,
    unlock,
    ...sessions,
    quick,
    duplicate,
    sessionCode,
    sessionText,
    isInterrupted,
  };
}
