<script setup>
import { api as bridgeApi } from "../../bridge/client.ts";
import { computed, nextTick, onBeforeUnmount, ref, watch } from "vue";
import {
  ArrowUp,
  House,
  RefreshCw,
  Folder,
  File,
  Ban,
  X,
  Ellipsis,
  Terminal,
} from "lucide-vue-next";
import Transfers from "./Transfers.vue";

const props = defineProps({
  id: String,
  active: Boolean,
  online: Boolean,
  cwd: String,
  revision: Number,
});
watch(() => props.revision, refresh);
const emit = defineEmits(["close", "cd", "edit", "count"]);
const panel = ref(null),
  list = ref(null),
  popup = ref(null),
  dialog = ref(null),
  nameInput = ref(null);
const dir = ref(""),
  address = ref(""),
  rows = ref([]),
  selection = ref(new Set());
const busy = ref(""),
  error = ref(""),
  notice = ref("");
const menu = ref(null),
  action = ref(""),
  name = ref("");
const selected = computed(() =>
  rows.value.filter((row) => !row.blocked && selection.value.has(row.name)),
);
const selectedNames = computed(() =>
  selected.value.filter((row) => !row.dir).map((row) => row.name),
);
const single = computed(() =>
  selected.value.length === 1 ? selected.value[0] : null,
);
const disabled = computed(() => !props.online || !props.id || !!busy.value);
const status = computed(
  () =>
    error.value ||
    busy.value ||
    notice.value ||
    (dir.value
      ? `${rows.value.length} 项 · 已选 ${selected.value.length} 项`
      : "等待连接"),
);
const fullPath = (item) => `${dir.value === "/" ? "" : dir.value}/${item.name}`;
const bytes = (n) => {
  const i = Math.min(4, Math.floor(Math.log(Math.max(1, n)) / Math.log(1024)));
  return `${(n / 1024 ** i).toFixed(i ? 1 : 0)} ${["B", "KB", "MB", "GB", "TB"][i]}`;
};
let version = 0,
  anchor = -1,
  pendingCwd = "",
  pendingRefresh = false;

function clearSelection() {
  selection.value = new Set();
  anchor = -1;
  notice.value = "";
}
function reset() {
  version++;
  pendingRefresh = false;
  pendingCwd =
    dir.value =
    address.value =
    busy.value =
    error.value =
    action.value =
      "";
  rows.value = [];
  menu.value = null;
  dialog.value?.close();
  clearSelection();
}
function resume() {
  if (!props.active || disabled.value || action.value) return;
  if (pendingCwd || pendingRefresh || !dir.value) {
    const target = pendingCwd || dir.value;
    pendingCwd = "";
    pendingRefresh = false;
    browse(target);
  }
}
function refresh() {
  pendingRefresh = true;
  resume();
}
async function browse(target, failure = "") {
  if (disabled.value || action.value) return;
  menu.value = null;
  const key = ++version,
    id = props.id;
  busy.value = "读取目录中…";
  notice.value = error.value = "";
  try {
    const api = bridgeApi;
    if (!target) target = await api.SFTPHome(id);
    if (key !== version) return;
    if (!target.startsWith("/")) throw new Error("请输入绝对路径");
    const data = await api.SFTPList(id, target);
    if (key !== version) return;
    if (dir.value !== target) {
      clearSelection();
      if (list.value) list.value.scrollTop = 0;
    } else {
      selection.value = new Set(
        data
          .filter((item) => !item.blocked && selection.value.has(item.name))
          .map((item) => item.name),
      );
      anchor = -1;
    }
    rows.value = data;
    address.value = dir.value = target;
    error.value = failure;
  } catch (e) {
    if (key !== version) return;
    address.value = dir.value;
    error.value = [failure, `读取 ${target || "登录目录"} 失败 · ${e}`]
      .filter(Boolean)
      .join(" · ");
  } finally {
    if (key === version) {
      busy.value = "";
      if (pendingCwd || pendingRefresh) resume();
    }
  }
}
watch(
  [() => props.id, () => props.online, () => props.cwd, () => props.active],
  ([id, online, cwd, active], [oldId, oldOnline, oldCwd]) => {
    const changed = id !== oldId || online !== oldOnline;
    if (changed) reset();
    if (changed || cwd !== oldCwd) pendingCwd = cwd?.startsWith("/") ? cwd : "";
    if (!active) {
      menu.value = null;
      dialog.value?.close();
      action.value = "";
    } else resume();
  },
  { immediate: true },
);
onBeforeUnmount(reset);

function select(event, index) {
  const toggle = event.ctrlKey || event.metaKey;
  const next = toggle ? new Set(selection.value) : new Set();
  if (event.shiftKey && anchor >= 0) {
    for (const item of rows.value.slice(
      Math.min(anchor, index),
      Math.max(anchor, index) + 1,
    )) {
      if (!item.blocked) next.add(item.name);
    }
  } else {
    const key = rows.value[index].name;
    if (next.has(key)) next.delete(key);
    else next.add(key);
    anchor = index;
  }
  selection.value = next;
  notice.value = "";
}
function selectAll() {
  selection.value = new Set(
    rows.value.filter((item) => !item.blocked).map((item) => item.name),
  );
  notice.value = "";
}
function open(item) {
  menu.value = null;
  if (!item || item.blocked || disabled.value) return;
  if (item.dir) browse(fullPath(item));
  else emit("edit", fullPath(item));
}
async function showMenu(event, index, toolbar = false) {
  if (disabled.value || !dir.value) return;
  if (!toolbar) {
    if (index == null) clearSelection();
    else if (!selection.value.has(rows.value[index].name)) select({}, index);
  }
  const bounds = panel.value.getBoundingClientRect();
  const x = event.clientX - bounds.left,
    y = event.clientY - bounds.top;
  menu.value = { left: "0px", top: "0px" };
  await nextTick();
  if (!popup.value) return;
  menu.value = {
    left: `${Math.max(0, Math.min(x, panel.value.clientWidth - popup.value.offsetWidth))}px`,
    top: `${Math.max(0, Math.min(y, panel.value.clientHeight - popup.value.offsetHeight))}px`,
  };
  popup.value.querySelector("button:enabled")?.focus({ preventScroll: true });
}
async function copyPaths() {
  menu.value = null;
  const key = version;
  try {
    const paths = selected.value.map(fullPath);
    await window.runtime.ClipboardSetText(
      paths.length ? paths.join("\n") : dir.value,
    );
    if (version === key) {
      error.value = "";
      notice.value = "已复制绝对路径";
    }
  } catch (e) {
    if (version === key) error.value = `复制失败 · ${e}`;
  }
}
async function ask(kind) {
  menu.value = null;
  if (
    disabled.value ||
    !dir.value ||
    (kind === "重命名" && !single.value) ||
    (kind === "删除" && !selected.value.length)
  )
    return;
  name.value = kind === "重命名" ? single.value.name : "";
  action.value = kind;
  await nextTick();
  if (!action.value) return;
  dialog.value.showModal();
  nameInput.value?.focus();
  nameInput.value?.select();
}
function cancel() {
  dialog.value.close();
  action.value = "";
  resume();
}
async function apply() {
  if (disabled.value || !action.value) return;
  const key = ++version,
    id = props.id,
    base = dir.value,
    kind = action.value;
  const items = selected.value,
    api = bridgeApi;
  busy.value = `${kind}中…`;
  dialog.value.close();
  action.value = "";
  let failure = "",
    removed = 0;
  try {
    if (kind === "删除") {
      for (const item of items) {
        await api.SFTPDelete(id, base, item.name);
        if (version !== key) return;
        removed++;
      }
    } else if (kind === "重命名") {
      await api.SFTPRename(id, base, items[0].name, name.value);
    } else {
      await api.SFTPCreate(id, base, name.value, kind === "新建文件夹");
    }
  } catch (e) {
    failure =
      kind === "删除"
        ? `已删除 ${removed}/${items.length} 项，${items[removed].name} 删除失败 · ${e}`
        : `${kind}失败 · ${e}`;
  }
  if (version !== key) return;
  busy.value = "";
  pendingRefresh = false;
  await browse(base, failure);
}
</script>

<template>
  <div
    ref="panel"
    class="files"
    :data-session="id"
    @keydown.stop
    @keydown.esc="menu = null"
    @pointerdown="menu = null"
  >
    <div class="tools">
      <button
        title="根目录"
        aria-label="根目录"
        :disabled="disabled"
        @click="browse('/')"
      >
        /
      </button>
      <button
        title="首页（登录目录）"
        aria-label="登录目录"
        :disabled="disabled"
        @click="browse('')"
      >
        <House />
      </button>
      <button
        title="上一级"
        aria-label="上一级"
        :disabled="disabled || !dir || dir === '/'"
        @click="browse(dir.slice(0, dir.lastIndexOf('/')) || '/')"
      >
        <ArrowUp />
      </button>
      <input
        class="address"
        v-model="address"
        :title="dir"
        aria-label="绝对路径"
        placeholder="绝对路径"
        :disabled="disabled"
        spellcheck="false"
        @keydown.enter.prevent="browse(address)"
        @keydown.esc="address = dir"
      />
      <button
        title="终端进入当前目录"
        aria-label="终端进入当前目录"
        :disabled="disabled || !dir"
        @click="emit('cd', dir)"
      >
        <Terminal />
      </button>
      <button
        title="刷新"
        aria-label="刷新"
        :disabled="disabled"
        @click="refresh"
      >
        <RefreshCw />
      </button>
      <button
        title="文件操作"
        aria-label="文件操作"
        :disabled="disabled || !dir"
        @click="showMenu($event, null, true)"
      >
        <Ellipsis />
      </button>
      <button
        title="关闭文件面板"
        aria-label="关闭文件面板"
        @click="emit('close')"
      >
        <X />
      </button>
    </div>
    <div
      class="entries"
      ref="list"
      :aria-busy="!!busy"
      tabindex="0"
      @click.self="clearSelection"
      @contextmenu.prevent="showMenu($event)"
      @keydown.ctrl.a.prevent="selectAll"
      @keydown.meta.a.prevent="selectAll"
      @keydown.f2.prevent="ask('重命名')"
      @keydown.delete.prevent="ask('删除')"
    >
      <div v-if="!online || !id" class="empty">连接 SSH 后可浏览文件</div>
      <div v-else-if="dir && !rows.length && !busy" class="empty">空目录</div>
      <button
        v-for="(item, index) in rows"
        :key="item.name"
        class="entry"
        :aria-pressed="selection.has(item.name)"
        :disabled="!!busy || item.blocked"
        :title="
          item.blocked
            ? '不支持链接、特殊文件或不安全文件名'
            : `双击${item.dir ? '打开' : '编辑'} ${item.name}`
        "
        @click="select($event, index)"
        @dblclick="open(item)"
        @keydown.enter.prevent="open(item)"
        @contextmenu.stop.prevent="!item.blocked && showMenu($event, index)"
      >
        <Ban v-if="item.blocked" /><Folder
          v-else-if="item.dir"
          class="folder"
        /><File v-else />
        <bdi>{{ item.name }}</bdi>
        <span class="date">{{
          new Date(item.modified * 1000).toLocaleString()
        }}</span>
        <span>{{
          item.blocked ? "已禁用" : item.dir ? "目录" : bytes(item.size)
        }}</span>
      </button>
    </div>
    <Transfers
      @count="emit('count', $event)"
      v-if="dir"
      :id="id"
      :dir="dir"
      :selected="selectedNames"
      :active="active"
      :online="online"
      @refresh="refresh"
    />
    <div v-else></div>
    <div
      class="summary"
      role="status"
      :class="{ failed: error }"
      :title="status"
    >
      <strong>SFTP</strong><span>{{ status }}</span>
    </div>
    <div
      v-if="menu"
      ref="popup"
      class="popup"
      :style="menu"
      @pointerdown.stop
      @contextmenu.prevent
      @focusout="!popup?.contains($event.relatedTarget) && (menu = null)"
    >
      <button v-if="single" @click="open(single)">
        {{ single.dir ? "打开目录" : "编辑文件" }}
      </button>
      <button @click="ask('新建文件')">新建文件</button>
      <button @click="ask('新建文件夹')">新建文件夹</button>
      <button v-if="single" @click="ask('重命名')">重命名</button>
      <button @click="copyPaths">复制路径</button>
      <button
        @click="
          selectAll();
          menu = null;
        "
      >
        全选
      </button>
      <button v-if="selected.length" class="danger" @click="ask('删除')">
        删除 {{ selected.length }} 项…
      </button>
    </div>
    <dialog ref="dialog" :aria-label="action" @cancel.prevent="cancel">
      <form @submit.prevent="apply">
        <strong>{{ action }} · {{ dir }}</strong>
        <template v-if="action === '删除'">
          <div>
            确认永久删除以下
            {{ selected.length }}
            项？只删除文件和空目录，不递归删除。遇到错误时停止。
          </div>
          <div class="targets">
            <div v-for="item in selected" :key="item.name">
              <bdi>{{ item.name }}</bdi>
            </div>
          </div>
        </template>
        <input
          v-else
          ref="nameInput"
          v-model="name"
          required
          aria-label="名称"
          placeholder="输入名称"
          autocomplete="off"
        />
        <div class="buttons">
          <button type="button" autofocus @click="cancel">取消</button
          ><button
            type="submit"
            :class="{ danger: action === '删除' }"
            :disabled="
              action !== '删除' &&
              (!name || (action === '重命名' && name === single?.name))
            "
          >
            确认{{ action }}
          </button>
        </div>
      </form>
    </dialog>
  </div>
</template>

<style scoped>
.files {
  position: relative;
  container-type: inline-size;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  grid-template-rows: 36px minmax(0, 1fr) 34px 24px;
  width: 100%;
  height: 100%;
  min-width: 0;
  min-height: 0;
  background: var(--canvas);
  color: var(--text);
  font-size: 12px;
  border-top: 1px solid var(--line);
}
.tools,
.summary,
.buttons {
  display: flex;
  align-items: center;
  gap: 3px;
  background: var(--surface);
  padding: 0 6px;
}
.tools button,
.entry,
.popup button {
  height: 28px;
  padding: 0 6px;
  color: var(--text);
  outline-offset: -2px;
}
.tools button {
  width: 27px;
  flex: none;
  font-weight: bold;
  font-size: 15px;
}
.tools svg,
.entry svg {
  width: 15px;
  height: 15px;
}
.tools input.address {
  min-width: 0;
  flex: 1;
  padding: 0 7px;
  font:
    13px/26px Consolas,
    monospace;
}
.entries {
  overflow: auto;
  scrollbar-width: thin;
  outline-offset: -1px;
}
.entry {
  width: 100%;
  padding: 0 10px;
  border-radius: 0;
  text-align: left;
}
.entry[aria-pressed="true"] {
  background: var(--selected);
  box-shadow: inset 2px 0 var(--blue);
  color: var(--text);
}
.entry[aria-pressed="true"]:hover {
  background: color-mix(in srgb, var(--selected), var(--blue) 12%);
}
.entry bdi,
.summary span {
  flex: 1;
  white-space: pre;
  overflow: hidden;
  text-overflow: ellipsis;
}
.entry span,
.empty,
.summary {
  color: var(--muted);
  font-variant-numeric: tabular-nums;
}
.entry span:last-child {
  min-width: 68px;
  text-align: right;
}
.empty {
  padding: 22px;
  text-align: center;
  pointer-events: none;
}
.summary {
  gap: 10px;
  padding: 0 10px;
  user-select: text;
}
.summary strong,
.folder,
.buttons button[type="submit"] {
  color: var(--blue);
}
.summary.failed span,
.popup .danger,
.buttons button.danger {
  color: var(--danger);
}
.popup {
  position: absolute;
  z-index: 10;
  min-width: 134px;
  max-height: 100%;
  overflow: auto;
  padding: 4px;
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--surface);
  box-shadow: 0 6px 20px #0008;
}
html[data-theme="light"] .popup {
  box-shadow: 0 6px 20px color-mix(in srgb, var(--text) 16%, transparent);
}
.popup button {
  width: 100%;
  justify-content: flex-start;
  padding: 0 12px;
}
dialog {
  width: min(360px, 90vw);
  overflow-wrap: anywhere;
}
.targets {
  max-height: 25vh;
  overflow: auto;
  white-space: pre-wrap;
}
.buttons {
  justify-content: flex-end;
  gap: 8px;
}
.buttons button[type="submit"] {
  background: var(--raised);
}
@container (max-width:560px) {
  .date {
    display: none;
  }
}
</style>
