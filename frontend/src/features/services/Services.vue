<script setup>
import { api as bridgeApi } from "../../bridge/client.ts";
import {
  computed,
  inject,
  ref,
  watch,
  nextTick,
  onBeforeUnmount,
  onDeactivated,
  onActivated,
} from "vue";
import { RefreshCw, ShieldCheck, Search, Settings2, X } from "lucide-vue-next";

const { feedback } = inject("workspace");
const props = defineProps({ id: String, server: Object, active: Boolean });
const api = () => bridgeApi;
const host = computed(() => props.server?.Name || props.server?.Host || "SSH");
const states = {
  active: "运行中",
  inactive: "已停止",
  failed: "异常",
  activating: "启动中",
  deactivating: "停止中",
  reloading: "重载中",
  refreshing: "刷新中",
  maintenance: "维护中",
};
const boot = {
  enabled: "已启用",
  disabled: "已禁用",
  static: "静态",
  masked: "已屏蔽",
  "masked-runtime": "临时屏蔽",
  "enabled-runtime": "临时启用",
  generated: "自动生成",
  indirect: "间接启用",
  transient: "临时",
  linked: "已链接",
};
const verbs = {
  start: "启动",
  stop: "停止",
  restart: "重启",
  enable: "启用开机启动",
  disable: "禁用开机启动",
};
const filters = {
  all: "全部",
  active: "运行",
  inactive: "停止",
  failed: "异常",
};
const list = ref([]),
  query = ref(""),
  filter = ref("all"),
  selected = ref("");
const loading = ref(false),
  busy = ref(false),
  error = ref("");
const dialog = ref(null),
  pending = ref(null),
  mode = ref(""),
  text = ref(""),
  detailError = ref("");
const output = ref(null),
  follow = ref(true),
  waiting = ref(false),
  mounted = ref(true);
const connected = computed(() => mounted.value && props.active && !!props.id);
const counts = computed(() => {
  const total = { all: list.value.length, active: 0, inactive: 0, failed: 0 };
  for (const row of list.value)
    if (Object.hasOwn(total, row.State)) total[row.State]++;
  return total;
});
const rows = computed(() => {
  const q = query.value.trim().toLowerCase();
  return list.value.filter(
    (r) =>
      (filter.value === "all" || r.State === filter.value) &&
      `${r.Name} ${r.Description}`.toLowerCase().includes(q),
  );
});
const current = computed(() =>
  rows.value.find((r) => r.Name === selected.value),
);
const templateUnit = (r) => r.Name.endsWith("@.service");
function actions(r) {
  if (!r || r.Protected || templateUnit(r)) return [];
  const result = [];
  if (r.State === "active") result.push("stop", "restart");
  else if (
    ["inactive", "failed"].includes(r.State) &&
    !r.Boot.startsWith("masked")
  )
    result.push("start");
  if (r.Boot === "enabled") result.push("disable");
  if (["disabled", "enabled-runtime"].includes(r.Boot)) result.push("enable");
  return result;
}
let epoch = 0,
  revision = 0,
  stream = "";
function release(key) {
  if (key) Promise.resolve(api().StopServiceLogs(key)).catch(() => {});
}
function closeView() {
  revision++;
  release(stream);
  stream = mode.value = text.value = detailError.value = "";
  waiting.value = false;
}
function cancel() {
  pending.value = null;
  dialog.value?.close();
}
function reset() {
  epoch++;
  cancel();
  closeView();
  list.value = [];
  selected.value = error.value = "";
  loading.value = busy.value = false;
}
async function refresh() {
  if (!connected.value || loading.value || busy.value) return;
  const token = epoch;
  loading.value = true;
  error.value = "";
  try {
    const data = await api().ListServices(props.id);
    if (token === epoch) list.value = data || [];
  } catch (e) {
    if (token === epoch) error.value = String(e);
  } finally {
    if (token === epoch) loading.value = false;
  }
}
watch(
  [connected, () => props.id],
  () => {
    reset();
    if (connected.value) refresh();
  },
  { immediate: true, flush: "sync" },
);
watch(
  () => current.value?.Name,
  () => {
    closeView();
    cancel();
  },
  { flush: "sync" },
);
onBeforeUnmount(reset);
onDeactivated(() => (mounted.value = false));
onActivated(() => (mounted.value = true));
function ask(action) {
  if (
    !connected.value ||
    busy.value ||
    loading.value ||
    !actions(current.value).includes(action)
  )
    return;
  pending.value = { name: selected.value, action };
  dialog.value.showModal();
}
async function execute() {
  const task = pending.value;
  cancel();
  if (
    !task ||
    task.name !== current.value?.Name ||
    busy.value ||
    loading.value ||
    !connected.value ||
    !actions(current.value).includes(task.action)
  )
    return;
  const token = epoch;
  busy.value = true;
  error.value = "";
  try {
    await api().ServiceAction(props.id, task.name, task.action);
    if (epoch !== token) return;
    feedback.value.show(
      "服务操作完成",
      `${task.name} · ${verbs[task.action]}成功`,
      true,
    );
  } catch (e) {
    if (epoch === token) feedback.value.show("服务操作失败", String(e));
    return;
  } finally {
    if (epoch === token) busy.value = false;
  }
  refresh();
}
async function view(kind) {
  if (!current.value || !connected.value) return;
  closeView();
  const token = revision,
    name = selected.value;
  mode.value = kind;
  waiting.value = follow.value = true;
  try {
    if (kind === "config") {
      const data = await api().ServiceConfig(props.id, name);
      if (revision === token) text.value = data || "未找到配置内容";
      return;
    }
    const key = await api().StartServiceLogs(props.id, name);
    if (revision !== token) return release(key);
    stream = key;
    const decoder = new TextDecoder();
    waiting.value = false;
    while (revision === token) {
      const data = await api().ReadServiceLogs(key);
      if (revision !== token) break;
      if (!data) continue;
      const bytes = Uint8Array.from(atob(data), (c) => c.charCodeAt(0));
      text.value = (text.value + decoder.decode(bytes, { stream: true })).slice(
        -131072,
      );
      await nextTick();
      if (revision === token && follow.value && output.value)
        output.value.scrollTop = output.value.scrollHeight;
    }
  } catch (e) {
    if (revision === token) detailError.value = String(e);
  } finally {
    if (revision === token) {
      waiting.value = false;
      release(stream);
      stream = "";
    }
  }
}
</script>

<template>
  <div class="services">
    <div class="bar">
      <Settings2 :size="18" /><strong>系统服务</strong
      ><span class="host">{{ host }}</span>
      <button :disabled="!connected || loading || busy" @click="refresh">
        <RefreshCw :size="14" />{{ loading ? "刷新中" : "刷新" }}
      </button>
    </div>
    <div class="tools">
      <div class="filters">
        <button
          v-for="(label, key) in filters"
          :key="key"
          :aria-pressed="key === filter"
          @click="filter = key"
        >
          {{ label }} <b :class="key">{{ counts[key] }}</b>
        </button>
      </div>
      <label class="lookup"
        ><Search :size="15" /><input
          v-model="query"
          aria-label="搜索服务名称或描述"
          type="search"
          placeholder="搜索名称或描述"
      /></label>
    </div>
    <div
      v-if="error || busy"
      role="status"
      :class="error ? 'failed' : 'message'"
    >
      {{ error || "正在执行操作…" }}
    </div>
    <div class="body-grid">
      <div class="units">
        <div v-if="!rows.length" class="empty">
          {{
            !connected
              ? "请先连接 SSH"
              : loading
                ? "正在读取服务…"
                : error
                  ? "请检查连接后刷新"
                  : "没有匹配的服务"
          }}
        </div>
        <button
          v-for="r in rows"
          :key="r.Name"
          class="unit"
          :aria-pressed="r.Name === selected"
          @click="selected = r.Name"
        >
          <span class="summary"
            ><strong :title="r.Name">{{ r.Name }}</strong
            ><small :title="r.Description">{{
              r.Description || "无描述"
            }}</small></span
          >
          <ShieldCheck v-if="r.Protected" :size="15" aria-label="受保护" />
          <span class="status" :class="r.State" :title="r.Sub">{{
            states[r.State] || "未知"
          }}</span>
          <span class="startup">开机 · {{ boot[r.Boot] || "未知" }}</span>
        </button>
      </div>
      <div v-if="current" class="detail">
        <div class="bar">
          <strong class="name">{{ current.Name }}</strong><button
            aria-label="关闭详情"
            @click="selected = ''"
          >
            <X :size="16" />
          </button>
        </div>
        <div class="controls">
          <span v-if="current.Protected" class="locked"
            >关键服务，仅可查看</span
          >
          <span v-else-if="templateUnit(current)"
            >模板服务，请选择具体实例</span
          >
          <button
            v-for="a in actions(current)"
            :key="a"
            :disabled="busy || loading"
            :class="{ failed: a === 'stop' }"
            @click="ask(a)"
          >
            {{ verbs[a] }}
          </button>
          <button :aria-pressed="mode === 'config'" @click="view('config')">
            配置
          </button>
          <button :aria-pressed="mode === 'logs'" @click="view('logs')">
            {{ mode === "logs" && !detailError ? "跟随中" : "跟随日志" }}
          </button>
        </div>
        <div v-if="mode" class="bar sub">
          <span>{{
            mode === "config" ? "单元配置 · 只读" : "系统日志 · 最近 150 行起"
          }}</span>
          <label v-if="mode === 'logs'"
            ><input type="checkbox" v-model="follow" />自动滚动</label
          >
          <button @click="closeView">
            {{ mode === "logs" ? "关闭日志" : "收起" }}
          </button>
        </div>
        <div v-if="detailError" role="alert" class="failed">
          {{ detailError }}
        </div>
        <pre v-if="mode" ref="output" tabindex="0">{{
          text || (waiting ? "正在读取…" : detailError ? "" : "等待新日志…")
        }}</pre>
      </div>
    </div>
    <dialog ref="dialog" aria-labelledby="service-confirm" @cancel="cancel">
      <template v-if="pending">
        <strong id="service-confirm">确认{{ verbs[pending.action] }}？</strong>
        <p>{{ host }} · {{ pending.name }}</p>
        <p>
          {{
            ["stop", "restart"].includes(pending.action)
              ? "操作可能中断现有连接和业务。"
              : ["enable", "disable"].includes(pending.action)
                ? "仅修改开机启动设置，当前运行状态保持不变。"
                : "将以当前 SSH 用户启动此服务。"
          }}
        </p>
        <div class="controls">
          <button autofocus @click="cancel">取消</button
          ><button class="confirm" @click="execute">
            确认{{ verbs[pending.action] }}
          </button>
        </div>
      </template>
    </dialog>
  </div>
</template>

<style scoped>
.services {
  container-type: inline-size;
  width: 100%;
  max-width: 1100px;
  height: 100%;
  min-height: 0;
  margin: auto;
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 12px;
  color: var(--text);
  background: var(--surface);
  font-size: 13px;
  overflow: auto;
  overflow-wrap: anywhere;
}
.bar,
.tools,
.controls,
.filters,
.lookup {
  display: flex;
  gap: 8px;
  align-items: center;
}
.host,
.name,
.summary {
  flex: 1;
  min-width: 0;
}
.host,
.summary strong,
small {
  display: block;
  white-space: nowrap;
  text-overflow: ellipsis;
  overflow: hidden;
}
.host,
small,
.startup,
.sub,
.empty,
.inactive {
  color: var(--muted);
  font-size: 12px;
}
button {
  background: var(--raised);
  border: 1px solid transparent;
  border-radius: 6px;
  color: var(--text);
  font: inherit;
  padding: 6px 10px;
  min-height: 32px;
  gap: 5px;
  justify-content: center;
  white-space: nowrap;
  cursor: pointer;
}
button:hover:enabled {
  background: var(--hover);
}
button:disabled {
  opacity: 0.55;
  cursor: wait;
}
button[aria-pressed="true"] {
  color: var(--blue);
  background: var(--selected);
  border-color: var(--blue);
}
button:focus-visible,
.lookup:focus-within,
pre:focus-visible {
  outline: 2px solid var(--blue);
  outline-offset: -2px;
}
.tools,
.controls {
  flex-wrap: wrap;
}
.filters {
  gap: 4px;
}
.filters button {
  padding-inline: 8px;
}
b {
  font-variant-numeric: tabular-nums;
}
.lookup {
  flex: 1 1 190px;
  background: var(--canvas);
  border: var(--border);
  padding: 0 10px;
  border-radius: 6px;
  color: var(--muted);
}
.lookup input {
  flex: 1;
  width: 0;
  min-width: 0;
  height: 32px;
  background: transparent;
  border: none;
  color: var(--text);
  outline: none;
  padding: 0;
}
.body-grid {
  flex: 1;
  min-height: 240px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.units,
.detail {
  min-height: 0;
  min-width: 0;
  border: var(--border);
  border-radius: 8px;
  overflow: auto;
}
.units {
  flex: 1;
  padding: 4px;
}
.empty {
  padding: 24px;
  text-align: center;
}
.unit {
  width: 100%;
  text-align: left;
  gap: 10px;
  background: transparent;
  padding: 9px;
  border-bottom-color: var(--line);
}
.summary strong,
.name,
pre {
  font-family: Consolas, monospace;
}
small {
  margin-top: 4px;
}
.startup {
  width: 92px;
}
.status {
  min-width: 42px;
}
.active,
.message {
  color: var(--green);
}
.failed {
  color: var(--danger);
}
.locked {
  color: var(--warning);
}
.detail {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 10px;
  background: var(--canvas);
  max-height: 64%;
}
.detail:has(pre) {
  flex: 1.5;
}
.sub {
  justify-content: space-between;
  flex-wrap: wrap;
}
.sub label {
  display: flex;
  align-items: center;
  gap: 4px;
}
.sub input {
  width: auto;
  height: auto;
}
pre {
  flex: 1;
  min-height: 90px;
  padding: 10px;
  margin: 0;
  overflow: auto;
  user-select: text;
  white-space: pre-wrap;
  background: var(--terminal);
  line-height: 1.55;
  font-size: 12px;
}
dialog {
  width: min(390px, 90vw);
  color: var(--text);
  background: var(--surface);
  border: var(--border);
  border-radius: 10px;
  padding: 20px;
}
dialog::backdrop {
  background: rgb(0 0 0 / 0.45);
}
dialog .controls {
  justify-content: flex-end;
}
.confirm,
.confirm:hover:enabled {
  color: var(--on-accent);
  background: var(--blue);
}
@container (min-width: 800px) {
  .body-grid {
    flex-direction: row;
  }
  .detail,
  .detail:has(pre) {
    flex: 1;
    max-height: none;
  }
  .body-grid:has(.detail) .unit {
    gap: 6px;
  }
}
</style>
