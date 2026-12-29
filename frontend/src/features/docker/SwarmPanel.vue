<script setup>
import { computed, nextTick, onBeforeUnmount, ref, watch } from "vue";
import { api } from "../../bridge/client.ts";

const props = defineProps({
  id: String,
  kind: String,
  host: String,
  query: String,
  refreshKey: Number,
  focusID: String,
  removeOnOpen: Boolean,
});
const emit = defineEmits(["busy", "updated", "focused"]);
const titles = { services: "集群服务", stacks: "应用栈", nodes: "节点" };
const verbs = {
  removeService: "删除服务",
  removeStack: "删除应用栈",
  scale: "扩缩容",
  redeploy: "重新部署",
  availability: "更改节点可用性",
};
const availability = { active: "启用", pause: "暂停调度", drain: "排空" };
const impacts = {
  active: "允许集群将新任务调度到该节点。",
  pause: "停止分配新任务，保留该节点上正在运行的任务。",
  drain:
    "停止该节点上的 Swarm 任务，并尝试在其他可用节点重新调度。容量不足时服务可能中断。",
  redeploy: "按服务更新策略替换集群中的服务任务，可能短暂中断服务。",
  removeService:
    "集群中该服务的全部副本都将停止，服务将被删除。此操作无法撤销。",
  removeStack:
    "将停止所有相关服务副本并删除下列栈资源，保留数据卷。此操作无法撤销。",
};
const resourceTypes = {
  service: "服务",
  network: "网络",
  config: "配置",
  secret: "密钥",
};
const rows = ref([]),
  loading = ref(false),
  error = ref(""),
  notice = ref("");
const selected = ref(""),
  view = ref(""),
  details = ref([]),
  detailError = ref(""),
  reading = ref(false);
const panel = ref(null),
  dialog = ref(null),
  pending = ref(null),
  submitting = ref(false);
const typedName = ref(""),
  replicas = ref("");
const target = (row) => (props.kind === "stacks" ? row.Name : row.ID);
const pinnedID = ref("");
watch(
  () => props.query,
  () => {
    pinnedID.value = "";
  },
);
const filtered = computed(() => {
  const q = props.query?.trim().toLowerCase();
  return rows.value.filter(
    (row) =>
      !q ||
      (pinnedID.value && row.ID === pinnedID.value) ||
      [
        row.Name,
        row.ID,
        row.Image,
        row.Stack,
        row.Ports,
        row.Mode,
        row.Role,
        row.Availability,
        row.State,
        row.Status,
        row.Node,
      ]
        .join(" ")
        .toLowerCase()
        .includes(q),
  );
});
const locked = computed(() => loading.value || submitting.value);
const deleting = computed(() =>
  ["removeService", "removeStack"].includes(pending.value?.action),
);
const validScale = computed(
  () =>
    /^(0|[1-9]\d*)$/.test(replicas.value) &&
    Number(replicas.value) <= 4294967295,
);
const canSubmit = computed(() => {
  const job = pending.value;
  if (!job || locked.value || !job.row.Name || !target(job.row)) return false;
  if (
    job.action === "removeStack" &&
    (reading.value ||
      detailError.value ||
      !details.value.length ||
      !details.value[0]?.Revision)
  )
    return false;
  if (deleting.value) return typedName.value === job.row.Name;
  return job.action !== "scale" || validScale.value;
});
const logs = computed(() => details.value.map((item) => item.Text).join("\n"));
function resourceLabel(item) {
  return [
    resourceTypes[item.Kind] || item.Kind,
    item.Name,
    item.ID,
    item.Replicas && `副本 ${item.Replicas}`,
  ]
    .filter(Boolean)
    .join(" · ");
}

let request = 0,
  inspection = 0,
  consumed = "",
  disposed = false;
function resetDetail() {
  inspection++;
  selected.value = view.value = detailError.value = "";
  details.value = [];
  reading.value = false;
}
async function inspect(row, kind) {
  resetDetail();
  const token = inspection;
  selected.value = target(row);
  view.value = kind;
  reading.value = true;
  try {
    const data = await api.DockerSwarmList(props.id, kind, selected.value);
    if (token !== inspection) return;
    details.value = data || [];
    if (
      kind === "resources" &&
      (details.value.filter((item) => item.Kind === "service").length !==
        Number(row.Replicas) ||
        details.value.some(
          (item) =>
            !item.Revision ||
            item.Revision !== details.value[0].Revision ||
            item.Stack !== row.Name,
        ))
    ) {
      detailError.value = "资源清单已变化，请刷新应用栈后重试。";
    }
  } catch (e) {
    if (token === inspection) detailError.value = String(e);
  } finally {
    if (token === inspection) reading.value = false;
  }
}
function toggle(row, kind) {
  if (selected.value === target(row) && view.value === kind) resetDetail();
  else inspect(row, kind);
}
function cancel() {
  dialog.value?.close();
  pending.value = null;
}
function ask(row, action, value = "") {
  if (locked.value || pending.value || !target(row) || !row.Name) return;
  typedName.value = "";
  replicas.value = row.Replicas?.split("/").pop().trim() || "";
  pending.value = { row, action, value };
  if (action === "removeStack") inspect(row, "resources");
  const job = pending.value;
  nextTick(() => {
    if (pending.value === job) dialog.value?.showModal();
  });
}
function focusService() {
  const id = props.focusID;
  if (props.kind !== "services" || !id || consumed === id) return false;
  consumed = id;
  pinnedID.value = id;
  const row = rows.value.find((item) => item.ID === id);
  if (row) {
    inspect(row, "tasks");
    if (props.removeOnOpen) ask(row, "removeService");
    nextTick(() =>
      panel.value
        ?.querySelector(".chosen")
        ?.scrollIntoView?.({ block: "nearest" }),
    );
  } else {
    resetDetail();
    error.value = `未找到完整 ID 为 ${id} 的服务，请检查集群或刷新列表。`;
  }
  emit("focused");
  return true;
}
async function refresh() {
  if (submitting.value || disposed) return;
  const token = ++request;
  const previous = selected.value,
    previousView = view.value;
  cancel();
  resetDetail();
  loading.value = true;
  error.value = "";
  emit("busy", true);
  try {
    const data = await api.DockerSwarmList(props.id, props.kind, "");
    if (token !== request) return;
    rows.value = data || [];
    loading.value = false;
    if (!focusService() && previous) {
      const row = rows.value.find((item) => target(item) === previous);
      if (row) inspect(row, previousView);
    }
    emit("updated");
  } catch (e) {
    if (token !== request) return;
    rows.value = [];
    error.value = String(e);
    if (
      props.kind === "services" &&
      props.focusID &&
      consumed !== props.focusID
    ) {
      consumed = props.focusID;
      emit("focused");
    }
  } finally {
    if (token === request) {
      loading.value = false;
      emit("busy", false);
    }
  }
}
async function execute() {
  if (!canSubmit.value) return;
  const { row, action, value } = pending.value;
  const argument =
    action === "removeStack"
      ? details.value[0].Revision
      : action === "scale"
        ? replicas.value
        : value;
  submitting.value = true;
  emit("busy", true);
  notice.value = "";
  let failure = "";
  try {
    await api.DockerSwarmAction(
      props.id,
      action,
      target(row),
      row.Name,
      argument,
    );
    if (!disposed) notice.value = `${row.Name} · ${verbs[action]}请求已提交`;
  } catch (e) {
    failure = `${verbs[action]}失败 · ${String(e)}`;
  } finally {
    if (!disposed) {
      submitting.value = false;
      cancel();
      const reload = refresh();
      const token = request;
      await reload;
      if (token === request && failure)
        error.value = [failure, error.value].filter(Boolean).join(" · ");
    }
  }
}
watch(
  () => props.focusID,
  (id) => {
    if (!id) consumed = "";
    else if (!locked.value) refresh();
  },
);
watch(() => props.refreshKey, refresh, { immediate: true });
onBeforeUnmount(() => {
  disposed = true;
  request++;
  resetDetail();
  cancel();
  emit("busy", false);
});
</script>

<template>
  <section ref="panel" class="swarm" :aria-label="titles[kind]">
    <div class="line muted" role="status">
      {{ titles[kind] }} · {{ filtered.length }} / {{ rows.length }}
      <span v-if="loading">正在刷新…</span>
      <span v-else-if="notice" class="accent">{{ notice }}</span>
    </div>
    <div v-if="error" class="card danger" role="alert">{{ error }}</div>
    <div v-if="!loading && !filtered.length && !error" class="empty">
      {{ rows.length ? "没有匹配的结果" : `暂无${titles[kind]}` }}
    </div>
    <article
      v-for="row in filtered"
      :key="target(row)"
      class="card"
      :class="{ chosen: selected && selected === target(row) }"
    >
      <div class="layout">
        <div>
          <div class="line">
            <strong>{{ row.Name }}</strong><span
              v-if="row.Mode || row.Role"
              class="badge"
              >{{ row.Mode || row.Role }}</span
            >
          </div>
          <code v-if="row.ID">{{ row.ID }}</code>
          <div v-if="row.Image" class="muted">{{ row.Image }}</div>
          <div v-if="row.Stack && kind === 'services'" class="muted">
            应用栈 · {{ row.Stack }}
          </div>
        </div>
        <div class="metrics muted">
          <template v-if="kind === 'nodes'">
            <span
              class="badge"
              :class="{
                live: (row.State || row.Status)?.toLowerCase() === 'ready',
              }"
              >{{ row.State || row.Status || "未知" }}</span
            >
            <span>可用性 · {{ row.Availability }}</span>
          </template>
          <span v-else
            >{{ kind === "stacks" ? "服务数" : "副本" }} ·
            {{ row.Replicas || "—" }}</span
          >
          <span v-if="row.Ports">端口 · {{ row.Ports }}</span>
          <span v-if="row.Status && (kind !== 'nodes' || row.State)">{{
            row.Status
          }}</span>
        </div>
      </div>
      <div class="line actions">
        <template v-if="kind === 'services'">
          <button
            v-for="(label, key) in { tasks: '详情与任务', logs: '日志' }"
            :key="key"
            :disabled="locked"
            :aria-expanded="selected === row.ID && view === key"
            @click="toggle(row, key)"
          >
            {{ label }}
          </button>
          <button
            v-if="row.Mode?.toLowerCase() === 'replicated'"
            :disabled="locked"
            @click="ask(row, 'scale')"
          >
            扩缩容
          </button>
          <button
            v-if="['replicated', 'global'].includes(row.Mode?.toLowerCase())"
            :disabled="locked"
            @click="ask(row, 'redeploy')"
          >
            重新部署
          </button>
          <button
            class="danger"
            :disabled="locked"
            @click="ask(row, 'removeService')"
          >
            删除服务
          </button>
        </template>
        <template v-else-if="kind === 'stacks'">
          <button
            :aria-expanded="selected === row.Name"
            :disabled="locked"
            @click="toggle(row, 'resources')"
          >
            栈资源
          </button>
          <button
            class="danger"
            :disabled="locked"
            @click="ask(row, 'removeStack')"
          >
            删除应用栈
          </button>
        </template>
        <template v-else>
          <button
            v-for="(label, key) in availability"
            :key="key"
            :class="{ danger: key === 'drain' }"
            :disabled="locked || row.Availability?.toLowerCase() === key"
            @click="ask(row, 'availability', key)"
          >
            {{ label }}
          </button>
        </template>
      </div>
      <div
        v-if="selected && selected === target(row)"
        class="detail"
        aria-live="polite"
      >
        <div v-if="reading" class="muted">正在读取…</div>
        <div v-else-if="detailError" class="danger">{{ detailError }}</div>
        <template v-else-if="view === 'logs'">
          <div class="muted">服务日志 · 最近 100 行</div>
          <pre tabindex="0">{{ logs || "暂无日志" }}</pre>
        </template>
        <template v-else-if="view === 'tasks'">
          <div class="muted">任务 · {{ details.length }}</div>
          <div v-for="task in details" :key="task.ID" class="entry">
            <div class="line">
              <strong>{{ task.Name || task.ID }}</strong><span
                class="badge"
                :class="{ live: task.State?.toLowerCase() === 'running' }"
                >{{ task.State }}</span
              >
            </div>
            <div>
              节点 · {{ task.Node || "待分配" }} · 期望状态 ·
              {{ task.Desired || "—" }}
            </div>
            <code>{{ task.ID }} {{ task.Image }}</code>
            <div class="muted">{{ task.Status }} {{ task.Text }}</div>
          </div>
        </template>
        <template v-else>
          <div class="muted">栈资源 · {{ details.length }}</div>
          <div
            v-for="item in details"
            :key="item.Kind + (item.ID || item.Name)"
            class="entry"
          >
            {{ resourceLabel(item) }}
          </div>
        </template>
      </div>
    </article>
    <dialog
      ref="dialog"
      aria-labelledby="swarm-title"
      @cancel.prevent="!submitting && cancel()"
    >
      <form v-if="pending" @submit.prevent="execute">
        <strong id="swarm-title"
          >{{ verbs[pending.action] }} · {{ pending.row.Name }}</strong
        >
        <div class="muted">主机 · {{ host || id }}</div>
        <code>{{ target(pending.row) }}</code>
        <div v-if="kind === 'services'">
          当前副本 · {{ pending.row.Replicas || "—" }} · {{ pending.row.Mode }}
          {{ pending.row.Stack }}
        </div>
        <div v-if="kind === 'nodes'">
          可用性 · {{ pending.row.Availability }} →
          {{ availability[pending.value] }} ({{ pending.value }})
        </div>
        <template v-if="pending.action === 'scale'">
          <label
            >目标副本数<input
              v-model="replicas"
              inputmode="numeric"
              :disabled="submitting"
              required
          /></label>
          <p v-if="!validScale" class="danger">
            请输入 0 到 4294967295 之间的整数。
          </p>
          <p v-else-if="replicas === '0'" class="danger">
            全部副本将停止，服务将不可用。
          </p>
          <p v-else>
            集群将创建或停止任务，使该服务达到 {{ replicas }} 个副本。
          </p>
        </template>
        <p v-else :class="{ danger: deleting || pending.value === 'drain' }">
          {{ impacts[pending.value || pending.action] }}
        </p>
        <template v-if="pending.action === 'removeStack'">
          <div>
            服务数 · {{ pending.row.Replicas }} · 资源数 · {{ details.length }}
          </div>
          <div v-if="reading" role="status">正在核对栈资源…</div>
          <div
            v-else-if="detailError || !details.length || !details[0]?.Revision"
            class="danger"
            role="alert"
          >
            {{ detailError || "缺少资源清单或指纹，请刷新后重试。" }}
          </div>
          <div class="resources" tabindex="0">
            <div
              v-for="item in details"
              :key="item.Kind + (item.ID || item.Name)"
              class="entry"
            >
              {{ resourceLabel(item) }}
            </div>
          </div>
        </template>
        <label v-if="deleting"
          >输入完整名称 <b>{{ pending.row.Name }}</b> 确认删除<input
            v-model="typedName"
            autocomplete="off"
            :disabled="submitting"
            required
        /></label>
        <div class="line actions">
          <button type="button" :disabled="submitting" @click="cancel">
            取消
          </button>
          <button
            type="submit"
            :class="
              deleting || pending.value === 'drain' ? 'danger' : 'primary'
            "
            :disabled="!canSubmit"
          >
            {{ submitting ? "正在提交…" : `确认${verbs[pending.action]}` }}
          </button>
        </div>
      </form>
    </dialog>
  </section>
</template>

<style scoped>
.swarm {
  --border: 1px solid #303946;
  --secondary: #a3b2c5;
  --accent: #75bcff;
  --warning: #ff9e98;
  --card: #151c25;
  --control: #1c2530;
  --field: #0a1018;
  --over: #283747;
  --ok: #70e4aa;
  --contrast: #081626;
  container-type: inline-size;
  min-width: 0;
  overflow-wrap: anywhere;
  padding-top: 12px;
  font-size: 13px;
  line-height: 1.55;
  color: #e6edf3;
  background: #0d1117;
  color-scheme: dark;
}
html[data-theme="light"] .swarm {
  --border: 1px solid var(--line);
  --secondary: var(--muted);
  --accent: var(--blue);
  --warning: var(--danger);
  --card: var(--surface);
  --control: var(--raised);
  --field: var(--raised);
  --over: var(--hover);
  --ok: var(--green);
  --contrast: var(--on-accent);
  color: var(--text);
  background: var(--canvas);
  color-scheme: light;
}
.line,
.metrics {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}
.layout {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(210px, 35%);
  gap: 10px;
}
.metrics {
  align-content: start;
  align-items: flex-start;
  flex-direction: column;
  gap: 4px;
}
.card,
dialog {
  background: var(--card);
  border: var(--border);
  border-radius: 8px;
  user-select: text;
}
.card {
  margin-top: 10px;
  padding: 13px;
}
.chosen {
  border-color: var(--accent);
}
.muted,
.badge {
  color: var(--secondary);
  font-size: 12px;
}
.badge {
  padding: 1px 7px;
  border-radius: 5px;
  background: var(--over);
}
.live {
  color: var(--ok);
  background: color-mix(in srgb, var(--ok) 12%, var(--card));
}
.actions,
.detail {
  margin-top: 10px;
  padding-top: 10px;
  border-top: var(--border);
}
.entry {
  padding: 7px 0;
  border-bottom: var(--border);
}
.entry:last-child {
  border: 0;
}
code,
pre {
  font:
    12px/1.6 Consolas,
    monospace;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
pre,
.resources {
  max-height: 32vh;
  overflow: auto;
  background: var(--field);
  padding: 10px;
  border-radius: 6px;
  margin: 8px 0;
}
.empty {
  padding: 48px 0;
  text-align: center;
  color: var(--secondary);
}
button,
input {
  box-sizing: border-box;
  min-height: 32px;
  padding: 5px 10px;
  border: var(--border);
  border-radius: 6px;
  background: var(--control);
  color: inherit;
  font: inherit;
  cursor: pointer;
}
input {
  display: block;
  width: 100%;
  margin-top: 6px;
  background: var(--field);
  cursor: text;
}
button:enabled:hover,
button[aria-expanded="true"] {
  background: var(--over);
  border-color: var(--accent);
}
button:disabled {
  opacity: 0.48;
  cursor: default;
}
:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: 1px;
}
.accent,
button[aria-expanded="true"] {
  color: var(--accent);
}
.danger {
  color: var(--warning);
}
button.primary {
  background: var(--accent);
  color: var(--contrast);
  font-weight: 600;
}
button.primary:enabled:hover {
  background: color-mix(in srgb, var(--accent) 90%, var(--contrast));
}
dialog {
  width: min(460px, 90vw);
  box-sizing: border-box;
  max-height: 90vh;
  padding: 20px;
  overflow: auto;
  overflow-wrap: anywhere;
  color: inherit;
}
dialog::backdrop {
  background: #02060db3;
}
dialog strong {
  font-size: 16px;
}
dialog .actions {
  justify-content: flex-end;
}
label,
dialog .muted {
  display: block;
  margin-top: 10px;
}
@container (max-width:670px) {
  .layout {
    grid-template-columns: 1fr;
    gap: 5px;
  }
  .metrics {
    flex-direction: row;
    gap: 10px;
  }
  .card {
    padding: 10px;
  }
  button {
    padding: 5px 8px;
  }
}
@media (pointer: coarse) {
  button,
  input {
    min-height: 44px;
  }
}
</style>
