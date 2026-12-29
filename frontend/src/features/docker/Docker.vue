<script setup>
import { api as bridgeApi } from "../../bridge/client.ts";
import { computed, inject, ref, watch, onBeforeUnmount } from "vue";
import SwarmPanel from "./SwarmPanel.vue";
import {
  Boxes,
  RefreshCw,
  Terminal,
  ScrollText,
  Download,
  Search,
  Layers,
  Container,
  Network,
} from "lucide-vue-next";
const { feedback } = inject("workspace");
const props = defineProps({ id: String, active: Boolean, server: Object });
const emit = defineEmits(["logs", "shell"]);
const api = () => bridgeApi;
const tabs = ["容器", "镜像", "Compose", "集群服务", "应用栈", "节点"];
const swarmKinds = ["services", "stacks", "nodes"];
const role = ref(""),
  jump = ref(null),
  swarmBusy = ref(false),
  refreshKey = ref(0);
const manager = computed(() => role.value === "manager");
const roleHint = computed(
  () =>
    ({
      worker: "当前为 Worker，请连接 Swarm Manager 管理集群。",
      inactive: "当前 Docker 未启用 Swarm。",
      unknown: "无法确认 Swarm 节点角色，请刷新后重试。",
    })[role.value] || "正在检查 Swarm 节点角色…",
);
const managed = (c) => !!(c.SwarmID || c.SwarmName || c.TaskID || c.Stack);
const removable = (c) => ["created", "exited", "dead"].includes(c.State);
function openService(c, remove = false) {
  if (!manager.value || !c.SwarmID || busy.value) return;
  jump.value = { id: props.id, service: c.SwarmID, remove };
  tab.value = 3;
}
function markUpdated() {
  updated.value = new Date().toLocaleTimeString("zh-CN", { hour12: false });
}
const states = {
  running: "运行中",
  exited: "已退出",
  created: "已创建",
  dead: "异常",
  paused: "已暂停",
  restarting: "重启中",
  removing: "删除中",
};
const verbs = {
  start: "启动",
  stop: "停止",
  restart: "重启",
  pull: "拉取",
  remove: "删除",
  removeContainer: "删除容器",
  stopRemove: "停止并删除",
  cleanupTask: "清理历史容器",
};
const tab = ref(0),
  query = ref(""),
  image = ref(""),
  containers = ref([]),
  images = ref([]),
  usage = ref({});
const loading = ref(false),
  busy = ref(""),
  error = ref(""),
  updated = ref(""),
  statsMessage = ref("");
const selected = ref(""),
  detail = ref(null),
  detailError = ref(""),
  pending = ref(null),
  dialog = ref(null);
const connected = computed(() => props.active && !!props.id);
const host = computed(() => props.server?.Name || props.server?.Host || "SSH");
const running = computed(
  () => containers.value.filter((c) => c.State === "running").length,
);
const projects = computed(() => {
  const groups = new Map();
  for (const c of containers.value) {
    if (!c.Project || managed(c)) continue;
    if (!groups.has(c.Project))
      groups.set(c.Project, { Name: c.Project, members: [] });
    groups.get(c.Project).members.push(c);
  }
  return [...groups.values()];
});
const rows = computed(() =>
  ([containers.value, images.value, projects.value][tab.value] || []).filter(
    (row) =>
      [
        row.Name,
        row.ID,
        row.Image,
        row.Project,
        row.Service,
        row.SwarmName,
        row.SwarmID,
        row.Stack,
        row.TaskID,
        row.Repository,
        row.Tag,
        row.Ports,
      ]
        .join(" ")
        .toLowerCase()
        .includes(query.value.trim().toLowerCase()),
  ),
);
const canStart = (c) => ["created", "exited"].includes(c.State);
const isRunning = (c) => c.State === "running";
const stat = (c) => usage.value[c.ID] || usage.value[c.ID.slice(0, 12)];
const imageName = (i) =>
  i.Repository === "<none>" ? "无标签镜像" : `${i.Repository}:${i.Tag}`;
let epoch = 0,
  request = 0,
  inspection = 0,
  timer;
function resetDetail() {
  inspection++;
  selected.value = "";
  detail.value = null;
  detailError.value = "";
}
function cancel() {
  pending.value = null;
  dialog.value?.close();
}
function invalidate() {
  epoch++;
  request++;
  clearTimeout(timer);
  resetDetail();
  cancel();
}
onBeforeUnmount(invalidate);
watch(
  [() => props.id, () => props.active, tab],
  () => {
    invalidate();
    role.value = "";
    swarmBusy.value = false;
    if (!connected.value || tab.value !== 3 || jump.value?.id !== props.id)
      jump.value = null;
    containers.value = [];
    images.value = [];
    usage.value = {};
    query.value =
      image.value =
      error.value =
      busy.value =
      updated.value =
      statsMessage.value =
        "";
    loading.value = false;
    refresh();
  },
  { immediate: true },
);
async function refresh() {
  clearTimeout(timer);
  if (!connected.value || busy.value) return;
  const token = ++request,
    id = props.id;
  loading.value = true;
  error.value = "";
  statsMessage.value = "";
  try {
    if (tab.value >= 3) {
      const currentRole = await api().DockerSwarmRole(id);
      if (token !== request) return;
      role.value = currentRole;
      if (!manager.value) jump.value = null;
      refreshKey.value++;
      return;
    }
    if (tab.value === 1) {
      const data = await api().DockerImages(id);
      if (token !== request) return;
      images.value = data;
    } else {
      const [data, currentRole] = await Promise.all([
        api().DockerContainers(id),
        tab.value === 0
          ? api()
              .DockerSwarmRole(id)
              .catch(() => "unknown")
          : "",
      ]);
      if (token !== request) return;
      role.value = currentRole;
      containers.value = data;
      if (selected.value && !data.some((c) => c.ID === selected.value))
        resetDetail();
    }
    markUpdated();
    if (tab.value === 0 && running.value) {
      statsMessage.value = "采集用量中…";
      try {
        const data = await api().DockerStats(id);
        if (token !== request) return;
        usage.value = Object.fromEntries(data.map((item) => [item.ID, item]));
        statsMessage.value = "";
      } catch (e) {
        if (token !== request) return;
        usage.value = {};
        statsMessage.value = "用量不可用 · " + String(e);
      }
    }
  } catch (e) {
    if (token !== request) return;
    if (tab.value >= 3) {
      role.value = "unknown";
      jump.value = null;
    }
    error.value = String(e);
  } finally {
    if (token === request) {
      loading.value = false;
      if (tab.value === 0 && !error.value) timer = setTimeout(refresh, 15000);
    }
  }
}
async function inspect(c) {
  const close = selected.value === c.ID;
  resetDetail();
  if (close) return;
  const token = inspection;
  selected.value = c.ID;
  try {
    const result = await api().DockerInspect(props.id, c.ID);
    if (token === inspection) detail.value = result;
  } catch (e) {
    if (token === inspection) detailError.value = String(e);
  }
}
function ask(action, name, targets) {
  if (!connected.value || busy.value || !targets.length) return;
  pending.value = { action, name, targets };
  dialog.value.showModal();
}
async function execute() {
  const job = pending.value,
    id = props.id,
    key = epoch;
  if (!job || !connected.value || busy.value) return;
  cancel();
  resetDetail();
  clearTimeout(timer);
  request++;
  loading.value = false;
  error.value = "";
  let count = 0;
  try {
    for (const target of job.targets) {
      busy.value = `正在${verbs[job.action]} ${count + 1} / ${job.targets.length}`;
      await api().DockerAction(id, job.action, target.ID);
      if (key !== epoch) return;
      count++;
    }
    feedback.value.show(
      "Docker 操作完成",
      `${job.name} · 已${verbs[job.action]}（${count}）`,
      true,
    );
    if (job.action === "pull") image.value = "";
  } catch (e) {
    if (key === epoch)
      feedback.value.show(
        `${verbs[job.action]}失败`,
        `已完成 ${count}/${job.targets.length} · ${String(e)}`,
      );
  } finally {
    if (key === epoch) {
      busy.value = "";
      refresh();
    }
  }
}
</script>
<template>
  <div class="docker">
    <div class="line top">
      <Boxes class="accent" /><strong>Docker</strong
      ><span class="host">{{ host }}</span
      ><span class="time">{{ updated && "更新于 " + updated }}</span
      ><button
        :disabled="!connected || !!busy || swarmBusy || loading"
        @click="
          resetDetail();
          refresh();
        "
      >
        <RefreshCw />{{ loading ? "刷新中" : "刷新" }}
      </button>
    </div>
    <div class="line tools">
      <button
        v-for="(label, i) in tabs"
        :key="label"
        :aria-pressed="tab === i"
        :disabled="!!busy || swarmBusy"
        @click="tab = i"
      >
        <component
          :is="[Container, Layers, Network, Boxes, Layers, Network][i]"
        />{{ label }}</button
      ><label
        ><Search /><input
          v-model="query"
          type="search"
          :placeholder="'搜索' + tabs[tab]"
          :aria-label="'搜索' + tabs[tab]"
      /></label>
    </div>
    <div class="scroll">
      <div v-if="!connected" class="empty">连接 SSH 后管理 Docker</div>
      <template v-else-if="tab >= 3">
        <div v-if="error" class="warning" role="alert">{{ error }}</div>
        <div v-else-if="!manager" class="empty">{{ roleHint }}</div>
        <SwarmPanel
          v-else
          :key="id + ':' + tab"
          :id="id"
          :kind="swarmKinds[tab - 3]"
          :host="[host, server?.Host].filter(Boolean).join(' · ')"
          :query="query"
          :refresh-key="refreshKey"
          :focusID="jump?.service"
          :remove-on-open="jump?.remove"
          @focused="jump = null"
          @busy="swarmBusy = $event"
          @updated="markUpdated"
        />
      </template>
      <template v-else>
        <div v-if="tab === 1" class="line pull">
          <input
            v-model.trim="image"
            maxlength="255"
            aria-label="镜像地址"
            placeholder="镜像地址，如 nginx:alpine"
            :disabled="!!busy"
            @keydown.enter.prevent="
              ask('pull', image, image ? [{ ID: image }] : [])
            "
          /><button
            class="primary"
            :disabled="!image || !!busy"
            @click="ask('pull', image, [{ ID: image }])"
          >
            <Download />拉取镜像
          </button>
        </div>
        <div class="summary">
          {{
            tab === 0
              ? `运行中 ${running} / ${containers.length} · 每 15 秒刷新`
              : tab === 1
                ? `${images.length} 条镜像记录`
                : "按 Compose 标签分组 · 仅操作现有容器，不按依赖顺序编排"
          }}
          <span v-if="tab === 0"
            >{{ statsMessage }}
            {{
              manager
                ? "Swarm · Manager"
                : role === "worker" || role === "unknown"
                  ? roleHint
                  : ""
            }}</span
          >
        </div>
        <div v-if="busy" class="feedback" role="status">
          {{ busy }}
        </div>
        <div v-if="error" class="warning" role="alert">
          {{ error }} {{ updated ? "· 当前显示上次结果" : "" }}
        </div>
        <div v-if="!rows.length && !error" class="empty">
          {{
            loading ? "正在读取…" : query ? "没有匹配项" : "暂无" + tabs[tab]
          }}
        </div>
        <template v-if="tab === 0">
          <div v-for="c in rows" :key="c.ID" class="record">
            <div class="layout">
              <div>
                <div class="line">
                  <b>{{ c.Name }}</b><span
                    class="badge"
                    :class="{ live: isRunning(c) }"
                    >{{ states[c.State] || c.State }}</span
                  >
                </div>
                <div v-if="managed(c)" class="sub">
                  <span class="badge accent">Swarm</span>
                  {{ c.SwarmName || c.SwarmID || "未知服务" }}
                  <span v-if="c.Stack"> · 应用栈 {{ c.Stack }}</span>
                </div>
                <code>{{ c.Image }}</code>
                <div class="sub">{{ c.Status }} · {{ c.ID.slice(0, 12) }}</div>
              </div>
              <div class="metrics">
                <span
                  >CPU
                  <code>{{
                    isRunning(c) ? stat(c)?.CPU || "—" : "—"
                  }}</code></span
                ><span
                  >内存
                  <code>{{
                    isRunning(c) ? stat(c)?.Memory || "—" : "—"
                  }}</code></span
                >
              </div>
            </div>
            <div class="ports">
              端口 <code>{{ c.Ports || "未映射" }}</code>
            </div>
            <div class="line actions">
              <button :aria-expanded="selected === c.ID" @click="inspect(c)">
                {{ selected === c.ID ? "收起" : "详情" }}</button><button
                @click="emit('logs', c.ID, c.Name)"
              >
                <ScrollText />日志</button
              ><button
                :disabled="!isRunning(c)"
                @click="emit('shell', c.ID, c.Name)"
              >
                <Terminal />终端</button
              ><span class="space" />
              <template v-if="managed(c)">
                <button
                  :disabled="!manager || !!busy || !c.SwarmID"
                  :title="manager ? '' : roleHint"
                  @click="openService(c)"
                >
                  查看服务
                </button>
                <button
                  v-if="
                    ['exited', 'dead'].includes(c.State) &&
                    c.TaskID &&
                    c.SwarmID
                  "
                  class="danger"
                  :disabled="!manager || !!busy"
                  :title="manager ? '仅清理已核实结束的任务容器' : roleHint"
                  @click="ask('cleanupTask', c.Name, [c])"
                >
                  清理历史容器
                </button>
                <button
                  class="danger"
                  :disabled="!manager || !!busy || !c.SwarmID"
                  :title="manager ? '影响该服务的所有副本' : roleHint"
                  @click="openService(c, true)"
                >
                  删除服务
                </button>
              </template>
              <template v-else>
                <button
                  v-if="canStart(c)"
                  class="accent"
                  :disabled="!!busy"
                  @click="ask('start', c.Name, [c])"
                >
                  启动</button
                ><template v-if="isRunning(c)"
                  ><button
                    :disabled="!!busy"
                    @click="ask('restart', c.Name, [c])"
                  >
                    重启</button
                  ><button
                    class="danger"
                    :disabled="!!busy"
                    @click="ask('stop', c.Name, [c])"
                  >
                    停止
                  </button></template
                >
                <button
                  v-if="removable(c) || isRunning(c)"
                  class="danger"
                  :disabled="!!busy"
                  @click="
                    ask(
                      isRunning(c) ? 'stopRemove' : 'removeContainer',
                      c.Name,
                      [c],
                    )
                  "
                >
                  {{ isRunning(c) ? "停止并删除" : "删除容器" }}
                </button>
              </template>
            </div>
            <div v-if="selected === c.ID" class="detail">
              <template v-if="detail">
                <code>{{ c.ID }}</code>
                <div>
                  创建于 {{ detail.Created }} · 启动于
                  {{
                    detail.Started.startsWith("0001")
                      ? "尚未启动"
                      : detail.Started
                  }}
                </div>
                <div>
                  网络 {{ detail.Network }} · 重启策略
                  {{ detail.RestartPolicy || "无" }} · 已重启
                  {{ detail.RestartCount }} 次 · 退出码 {{ detail.ExitCode }}
                </div>
                <b>挂载（{{ detail.Mounts.length }}）</b>
                <div v-for="m in detail.Mounts" :key="m.Destination">
                  {{ m.Type }} · {{ m.RW ? "读写" : "只读" }}
                  <code>{{ m.Source || "—" }} → {{ m.Destination }}</code>
                </div> </template
              >{{ detailError || (!detail ? "读取详情中…" : "") }}
            </div>
          </div></template
        >
        <template v-else-if="tab === 1"
          ><div
            v-for="i in rows"
            :key="i.ID + i.Repository + ':' + i.Tag"
            class="record line"
          >
            <div class="space">
              <b>{{ imageName(i) }}</b>
              <div class="sub">
                {{ i.ID.slice(7, 19) }} · {{ i.Size }} · {{ i.Created }}
              </div>
            </div>
            <button
              class="danger"
              :disabled="!!busy"
              @click="ask('remove', imageName(i), [i])"
            >
              删除
            </button>
          </div></template
        >
        <template v-else
          ><div v-for="p in rows" :key="p.Name" class="record">
            <div class="line">
              <b>{{ p.Name }}</b><span class="badge"
                >运行中 {{ p.members.filter(isRunning).length }} /
                {{ p.members.length }}</span
              >
            </div>
            <div v-for="c in p.members" :key="c.ID" class="sub">
              {{ c.Service }} · {{ c.Name }} · {{ states[c.State] || c.State }}
            </div>
            <div class="line actions">
              <button
                v-for="action in ['start', 'restart', 'stop']"
                :key="action"
                :class="{ danger: action === 'stop' }"
                :disabled="
                  !!busy ||
                  !p.members.some(action === 'start' ? canStart : isRunning)
                "
                @click="
                  ask(
                    action,
                    p.Name,
                    p.members.filter(action === 'start' ? canStart : isRunning),
                  )
                "
              >
                {{ verbs[action] }}可用容器
              </button>
            </div>
          </div></template
        >
      </template>
    </div>
    <dialog ref="dialog" @cancel="cancel">
      <template v-if="pending"
        ><strong>确认{{ verbs[pending.action] }} {{ pending.name }}？</strong>
        <p>{{ host }} · {{ server?.Host }} · {{ pending.targets.length }} 项</p>
        <div class="targets">
          <div v-for="t in pending.targets" :key="t.ID">
            <code>{{ t.Name }} {{ t.ID }}</code>
          </div>
        </div>
        <p
          v-if="
            ['removeContainer', 'stopRemove', 'cleanupTask'].includes(
              pending.action,
            )
          "
          class="danger"
        >
          <template v-if="pending.action === 'stopRemove'"
            >将先停止容器，中断服务。若删除失败，容器可能保持停止状态。</template
          >
          <template v-if="pending.action === 'cleanupTask'"
            >仅清理本机已核实结束的任务容器，保留集群服务。无法确认任务状态时取消清理。</template
          >
          容器可写层数据将丢失，保留挂载的数据卷和镜像。
        </p>
        <p v-if="pending.action === 'remove'">
          按镜像 ID 删除，不强制移除。多个标签或容器引用可能导致失败。
        </p>
        <p v-if="['stop', 'restart'].includes(pending.action)">
          服务将中断。多容器操作逐个执行，失败后停止，不回滚。
        </p>
        <div class="line">
          <button autofocus @click="cancel">取消</button
          ><button class="primary" @click="execute">
            确认{{ verbs[pending.action] }}
          </button>
        </div></template
      >
    </dialog>
  </div>
</template>
<style scoped>
.docker {
  container-type: inline-size;
  display: flex;
  flex-direction: column;
  height: 100%;
  width: 100%;
  min-width: 0;
  min-height: 0;
  color: #e6edf3;
  background: #0d1117;
  font-size: 13px;
  line-height: 1.55;
  overflow: auto;
  overflow-wrap: anywhere;
  --edge: 1px solid #303946;
  --dim: #a3b2c5;
  --sky: #75bcff;
}
.line,
.tools label,
.metrics {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}
.top,
.tools {
  padding: 10px 14px;
  border-bottom: var(--edge);
  background: #11171f;
}
.top strong,
dialog strong {
  font-size: 16px;
}
.host,
.space,
.tools label,
.pull input {
  flex: 1;
  min-width: 0;
}
.host {
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.time,
.host,
.summary,
.sub,
.metrics,
.ports {
  color: var(--dim);
  font-size: 12px;
}
.docker button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  min-height: 32px;
  white-space: nowrap;
  padding: 5px 10px;
  background: #1c2530;
  border: var(--edge);
  color: inherit;
  border-radius: 6px;
  cursor: pointer;
}
.docker button:enabled:hover {
  background: #283747;
  border-color: #6384a6;
}
.docker button:disabled {
  opacity: 0.48;
  cursor: default;
}
.docker button[aria-pressed="true"] {
  background: #153451;
  color: var(--sky);
  border-color: #285986;
}
.docker button.primary {
  color: #081626;
  background: var(--sky);
  font-weight: 600;
}
.docker button.primary:hover {
  background: #a2d2ff;
}
.docker .accent {
  color: var(--sky);
}
.docker .danger,
.warning {
  color: #ff9e98;
}
.docker :focus-visible {
  outline: 2px solid var(--sky);
  outline-offset: 1px;
}
.docker svg {
  width: 16px;
  height: 16px;
  flex: none;
}
.tools,
.summary {
  flex-wrap: wrap;
}
.tools label {
  flex-basis: 150px;
  position: relative;
}
.tools label svg {
  position: absolute;
  left: 9px;
  color: var(--dim);
}
.docker input {
  width: 100%;
  height: 33px;
  border: var(--edge);
  border-radius: 6px;
  padding: 5px 9px;
  background: #0a1018;
  color: inherit;
}
.tools input {
  padding-left: 31px;
}
.scroll {
  overflow: auto;
  flex: 1;
  padding: 0 14px 14px;
  scrollbar-gutter: stable;
}
.summary,
.pull {
  padding-top: 12px;
}
.summary {
  display: flex;
  justify-content: space-between;
  gap: 8px;
}
.record,
.feedback,
.warning {
  padding: 13px;
  margin-top: 10px;
  background: #151c25;
  border: var(--edge);
  border-radius: 8px;
  user-select: text;
}
.feedback {
  color: var(--sky);
}
.layout {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(210px, 35%);
  gap: 10px;
}
.metrics {
  align-items: flex-start;
  flex-direction: column;
  gap: 3px;
}
.badge {
  flex: none;
  color: #c2ccda;
  background: #28313f;
  border-radius: 5px;
  padding: 1px 7px;
  font-size: 12px;
}
.live {
  background: #12382d;
  color: #70e4aa;
}
.sub,
.ports,
.metrics {
  margin-top: 4px;
}
.docker code {
  color: #c1d7ed;
  font:
    12px/1.6 Consolas,
    monospace;
  white-space: pre-wrap;
}
.actions,
.detail {
  margin-top: 10px;
  border-top: var(--edge);
  padding-top: 10px;
  flex-wrap: wrap;
}
.detail {
  line-height: 2;
  color: #b8c9dd;
}
.empty {
  text-align: center;
  color: var(--dim);
  padding: 48px 0;
}
.docker dialog {
  width: min(410px, 90vw);
  background: #161e29;
  color: inherit;
  border: var(--edge);
  border-radius: 10px;
  padding: 20px;
  overflow-wrap: anywhere;
}
.docker dialog::backdrop {
  background: #02060db3;
}
.targets {
  max-height: 30vh;
  overflow: auto;
  margin: 12px 0;
  user-select: text;
}
.docker dialog .line {
  justify-content: flex-end;
}
html[data-theme="light"] .docker {
  --edge: 1px solid var(--line);
  --dim: var(--muted);
  --sky: var(--blue);
  color-scheme: light;
  background: var(--canvas);
  color: var(--text);
}
html[data-theme="light"]
  .docker
  :is(.top, .tools, .record, .feedback, .warning, dialog) {
  background: var(--surface);
}
html[data-theme="light"] .docker :is(button, input, .badge) {
  background: var(--raised);
}
html[data-theme="light"] .docker button:enabled:hover {
  background: var(--hover);
  border-color: var(--blue);
}
html[data-theme="light"] .docker button[aria-pressed="true"] {
  background: var(--selected);
  border-color: var(--blue);
}
html[data-theme="light"] .docker button.primary {
  background: var(--blue);
  color: var(--on-accent);
  border-color: transparent;
}
html[data-theme="light"] .docker button.primary:enabled:hover {
  background: color-mix(in srgb, var(--blue) 90%, black);
}
html[data-theme="light"] .docker :is(.danger, .warning) {
  color: var(--danger);
}
html[data-theme="light"] .docker :is(code, .detail, .badge) {
  color: var(--text);
}
html[data-theme="light"] .docker .badge.live {
  background: color-mix(in srgb, var(--green) 8%, var(--surface));
  color: var(--green);
}
html[data-theme="light"] .docker input::placeholder {
  color: var(--muted);
}
@container (max-width:670px) {
  .layout {
    grid-template-columns: 1fr;
    gap: 0;
  }
  .metrics {
    flex-direction: row;
    flex-wrap: wrap;
    gap: 12px;
  }
  .tools,
  .top {
    padding: 9px 10px;
    gap: 6px;
  }
  .tools button,
  .actions button {
    padding: 5px 8px;
  }
  .scroll {
    padding: 0 10px 12px;
  }
  .record {
    padding: 10px;
  }
  .tools button svg {
    display: none;
  }
  .actions {
    gap: 6px;
  }
}
@container (max-width:480px) {
  .time {
    display: none;
  }
  .tools {
    flex-wrap: wrap;
  }
  .tools label {
    min-width: 110px;
  }
}
</style>
