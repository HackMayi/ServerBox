<script setup>
import {
  computed,
  inject,
  nextTick,
  onBeforeUnmount,
  onActivated,
  onDeactivated,
  ref,
  watch,
} from "vue";
import {
  Activity,
  FileCode2,
  ListChecks,
  Plus,
  SquareTerminal,
} from "lucide-vue-next";
import { automationApi as api } from "./api.ts";
import {
  analysisHosts,
  buildRequest,
  builtinDiskTimeout,
  isBuiltinScript,
  limits,
  onlineTargets,
  selectAllTargets,
  targetOf,
  stateText,
} from "./automation.js";

const props = defineProps({
  tabs: { type: Array, default: () => [] },
  servers: { type: Array, default: () => [] },
  active: Boolean,
});
const { feedback } = inject("workspace");
const section = ref("batch"),
  error = ref(""),
  busy = ref(false);
const scripts = ref([]),
  tasks = ref([]),
  rules = ref([]),
  selected = ref([]);
const scriptID = ref(""),
  name = ref(""),
  body = ref(""),
  timeout = ref(60);
const preview = ref(null),
  removal = ref(null),
  focusedTask = ref("");
const monitorSession = ref(""),
  interval = ref(60),
  retention = ref(7),
  historyRule = ref("");
const history = ref(null),
  historyBusy = ref(false),
  historyEpoch = ref(0);
const visible = ref(true);
const primed = ref(false);
const dialogElement = ref(null);
let previousFocus;
const dialogOpen = computed(() => !!preview.value || !!removal.value);
watch(dialogOpen, async (open) => {
  if (open) {
    previousFocus = document.activeElement;
    await nextTick();
    dialogElement.value?.querySelector("button")?.focus();
  } else previousFocus?.focus?.();
});
function trapDialog(event) {
  if (event.key === "Escape" && !busy.value) {
    preview.value = null;
    removal.value = null;
  }
  if (event.key !== "Tab") return;
  const buttons = [
    ...(dialogElement.value?.querySelectorAll("button:not(:disabled)") || []),
  ];
  if (!buttons.length) {
    event.preventDefault();
    return;
  }
  const first = buttons[0],
    last = buttons[buttons.length - 1];
  if (event.shiftKey && document.activeElement === first) {
    event.preventDefault();
    last.focus();
  } else if (!event.shiftKey && document.activeElement === last) {
    event.preventDefault();
    first.focus();
  }
}
const targets = computed(() => onlineTargets(props.tabs));
const hosts = computed(() => analysisHosts(props.servers, props.tabs));
const savedScripts = computed(
  () => scripts.value.filter((script) => !isBuiltinScript(script)).length,
);
const builtinSelected = computed(() =>
  isBuiltinScript(scripts.value.find((script) => script.ID === scriptID.value)),
);
const task = computed(() =>
  tasks.value.find((t) => t.ID === focusedTask.value),
);
let timer,
  polling = false,
  disposed = false;
const enabled = () => props.active && visible.value && !disposed;
const textError = (e) => (e instanceof Error ? e.message : String(e));
const time = (value) => (value ? new Date(value).toLocaleString() : "—");
async function action(work) {
  if (busy.value) return;
  busy.value = true;
  error.value = "";
  try {
    await work();
  } catch (e) {
    if (!disposed) feedback.value.show("操作失败", textError(e));
  } finally {
    busy.value = false;
  }
}
function edit(script) {
  scriptID.value = script?.ID || "";
  name.value = script?.Name || "";
  body.value = script?.Body || "";
  if (isBuiltinScript(script)) timeout.value = builtinDiskTimeout;
}
function selectAllServers() {
  selected.value = selectAllTargets(props.servers);
}
watch(
  () => props.servers.map((server) => server.ID).join(","),
  () => {
    const ids = new Set(props.servers.map((server) => server.ID));
    selected.value = selected.value.filter((id) => ids.has(id));
  },
);
async function reload() {
  const [s, t, r] = await Promise.all([
    api.OperationScripts(),
    api.OperationTasks(),
    api.HistoryRules(),
  ]);
  if (disposed) return;
  scripts.value = s || [];
  tasks.value = t || [];
  rules.value = r || [];
  if (!primed.value) {
    primed.value = true;
    const builtin = scripts.value.find((script) => isBuiltinScript(script));
    if (builtin && !scriptID.value && !name.value && !body.value) edit(builtin);
  }
}
async function poll() {
  clearTimeout(timer);
  if (!enabled() || polling) return;
  polling = true;
  try {
    await reload();
  } catch (e) {
    if (!disposed) error.value = textError(e);
  } finally {
    polling = false;
    if (enabled()) timer = setTimeout(poll, 2000);
  }
}
watch(
  () => props.active,
  (value) => {
    if (value) poll();
    else clearTimeout(timer);
  },
  { immediate: true },
);
onActivated(() => {
  visible.value = true;
  poll();
});
onDeactivated(() => {
  visible.value = false;
  clearTimeout(timer);
});
onBeforeUnmount(() => {
  disposed = true;
  clearTimeout(timer);
  historyEpoch.value++;
});
watch(historyRule, () => {
  historyEpoch.value++;
  history.value = null;
});
function saveScript() {
  action(async () => {
    const saved = await api.SaveOperationScript({
      ID: builtinSelected.value ? "" : scriptID.value,
      Name: name.value,
      Body: body.value,
    });
    edit(saved);
    await reload();
    feedback.value.show("保存成功", "脚本已保存在本地，尚未执行。", true);
  });
}
function prepare() {
  action(async () => {
    const request = buildRequest(
      props.tabs,
      [...selected.value],
      name.value,
      body.value,
      timeout.value,
      props.servers,
    );
    preview.value = await api.PrepareOperation(request);
  });
}
function execute() {
  action(async () => {
    const p = preview.value;
    if (!p) return;
    focusedTask.value = await api.StartOperation(p.Token, true);
    preview.value = null;
    section.value = "tasks";
    await reload();
  });
}
function removeConfirmed() {
  action(async () => {
    const item = removal.value;
    if (!item) return;
    if (item.kind === "script") {
      await api.DeleteOperationScript(item.ID);
      if (scriptID.value === item.ID) edit(null);
    } else {
      await api.DeleteHistoryRule(item.ID);
      if (historyRule.value === item.ID) historyRule.value = "";
    }
    removal.value = null;
    await reload();
  });
}
function cancelTask(id) {
  action(async () => {
    await api.CancelOperation(id);
    await reload();
  });
}
function enableMonitoring() {
  action(async () => {
    const tab = targets.value.find((t) => t.id === monitorSession.value);
    if (!tab) throw new Error("请选择当前在线主机会话");
    await api.SaveHistoryRule({
      ID: "",
      Target: targetOf(tab),
      IntervalSeconds: interval.value,
      RetentionDays: retention.value,
      Enabled: true,
    });
    await reload();
    feedback.value.show("长期监控已开启", "客户端和所选会话须持续在线。", true);
  });
}
function toggleRule(rule) {
  action(async () => {
    await api.SaveHistoryRule({ ...rule, Enabled: !rule.Enabled });
    await reload();
  });
}
async function readHistory(older = false) {
  if (!historyRule.value || historyBusy.value) return;
  const epoch = ++historyEpoch.value;
  historyBusy.value = true;
  error.value = "";
  try {
    const page = await api.ReadHistory(
      historyRule.value,
      older ? history.value?.Before || 0 : 0,
      100,
    );
    if (epoch === historyEpoch.value && !disposed) history.value = page;
  } catch (e) {
    error.value = textError(e);
  } finally {
    historyBusy.value = false;
  }
}
</script>

<template>
  <div class="automation-center">
    <header class="automation-heading">
      <div>
        <h1>自动化中心</h1>
        <p>选择目标并审核脚本后再执行。离开此页后，任务会继续在后台运行。</p>
      </div>
      <div class="online-count" :class="{ connected: targets.length }">
        <span>{{ targets.length }} 个在线会话</span>
        <span>已配置 {{ servers.length }} 台服务器</span>
      </div>
    </header>
    <nav aria-label="自动化功能" class="automation-tabs">
      <button
        v-for="item in [
          ['batch', '批量操作与脚本', SquareTerminal],
          ['tasks', '任务与结果', ListChecks],
          ['history', '长期监控', Activity],
        ]"
        :key="item[0]"
        :aria-pressed="section === item[0]"
        @click="section = item[0]"
      >
        <component :is="item[2]" aria-hidden="true" />{{ item[1] }}
      </button>
    </nav>
    <p v-if="error" role="alert" class="automation-error">{{ error }}</p>
    <div v-show="section === 'batch'" class="automation-grid">
      <aside class="automation-card">
        <div class="card-heading">
          <h2>本地脚本库</h2>
          <button @click="edit(null)"><Plus aria-hidden="true" />新建</button>
        </div>
        <p class="muted">
          已保存 {{ savedScripts }} / 100 个脚本，每个上限 64
          KiB。内置脚本可直接使用，修改后请另存。选择、编辑或保存脚本均不会执行。
        </p>
        <div
          v-for="s in scripts"
          :key="s.ID"
          class="script-row"
          :class="{ chosen: scriptID === s.ID }"
        >
          <button class="script-name" @click="edit(s)">
            {{ s.Name
            }}<small v-if="isBuiltinScript(s)" class="builtin-tag"
              >内置</small
            ></button
          ><button
            v-if="!isBuiltinScript(s)"
            :disabled="busy"
            :aria-label="`删除脚本 ${s.Name}`"
            @click="removal = { ...s, kind: 'script' }"
          >
            删除
          </button>
        </div>
      </aside>
      <section class="automation-card script-editor">
        <h2>执行内容</h2>
        <label
          >脚本名称<input
            v-model="name"
            maxlength="160"
            placeholder="例如：检查系统状态"
        /></label>
        <label
          >完整脚本<textarea
            v-model="body"
            spellcheck="false"
            rows="12"
            placeholder="输入 shell 脚本；默认使用远端 sh，保持当前用户权限"
          />
        </label>
        <div class="editor-actions">
          <button :disabled="busy" @click="saveScript">
            {{
              builtinSelected
                ? "另存为新脚本"
                : scriptID
                  ? "保存修改"
                  : "保存至脚本库"
            }}</button><label
            >单机超时（秒）<input
              v-model.number="timeout"
              type="number"
              min="1"
              max="600"
          /></label>
        </div>
        <div class="card-heading target-heading">
          <h2>
            选择执行目标
            <small>{{ selected.length }} / {{ limits.targets }}</small>
          </h2>
          <div class="target-actions">
            <button :disabled="busy || !hosts.length" @click="selectAllServers">
              全选服务器
            </button>
            <button :disabled="busy || !selected.length" @click="selected = []">
              清空
            </button>
          </div>
        </div>
        <p v-if="!hosts.length" class="empty">
          当前没有已配置服务器。仍可管理脚本和查看历史；请先添加服务器，再勾选部分主机或全选后检查连接。
        </p>
        <label v-for="item in hosts" :key="item.server.ID" class="target-row"
          ><input
            v-model="selected"
            type="checkbox"
            :value="item.server.ID"
            :disabled="
              !selected.includes(item.server.ID) &&
              selected.length >= limits.targets
            "
          /><span
            ><strong>{{ item.server.Name || item.server.Host }}</strong
            ><small
              >{{ item.server.Group?.trim() || "默认分组" }} ·
              {{ item.server.User }}@{{ item.server.Host }}:{{
                item.server.Port
              }}
              · {{ item.online ? "已连接" : "未连接" }}</small
            ></span
          ></label
        >
        <p class="muted">
          可勾选部分服务器，或全选已配置主机（最多{{
            limits.targets
          }}台）。审核前会逐台检查连接：已在线的直接复用，未连接的使用已保存凭据尝试连接。全部检查完成后，仅对连通成功的主机执行分析。全局并发3台。每台标准输出和错误输出各64KiB。不会提权，也不会弹出密码框或分配交互终端。
          <template v-if="hosts.length > limits.targets">
            当前已配置 {{ hosts.length }} 台，全选只会纳入前
            {{ limits.targets }} 台。
          </template>
        </p>
        <button
          class="primary"
          :disabled="busy || !selected.length"
          @click="prepare"
        >
          {{ busy ? "正在检查服务器连接…" : "检查连接并审核脚本" }}
        </button>
      </section>
    </div>
    <div v-show="section === 'tasks'" class="automation-grid">
      <aside class="automation-card">
        <h2>任务列表</h2>
        <p class="muted">
          内存保留最近20项，队列满时仅淘汰已结束任务。切换页面不会取消任务。
        </p>
        <p v-if="!tasks.length" class="empty">尚未启动任务。</p>
        <button
          v-for="t in tasks"
          :key="t.ID"
          class="task-item"
          :aria-pressed="focusedTask === t.ID"
          @click="focusedTask = t.ID"
        >
          <strong>{{ t.Name }}</strong><small
            >{{ time(t.CreatedAt) }} · {{ stateText(t.State) }}</small
          >
        </button>
      </aside>
      <section class="automation-card">
        <template v-if="task"
          ><div class="card-heading">
            <h2>{{ task.Name }}</h2>
            <button
              :disabled="busy || task.State === 'finished'"
              @click="cancelTask(task.ID)"
            >
              取消任务
            </button>
          </div>
          <details>
            <summary>查看固定脚本快照</summary>
            <pre>{{ task.Body }}</pre>
          </details>
          <article
            v-for="r in task.Results"
            :key="r.Target.ServerID || r.Target.SessionID"
            class="result-row"
          >
            <div class="card-heading">
              <strong
                >{{ r.Target.Name }} · {{ r.Target.User }}@{{
                  r.Target.Host
                }}:{{ r.Target.Port }}</strong
              ><span>{{ stateText(r.State) }}</span>
            </div>
            <small>{{ time(r.StartedAt) }} → {{ time(r.FinishedAt) }}</small>
            <p v-if="r.Error" class="automation-error">{{ r.Error }}</p>
            <pre>{{ r.Output || "暂无已完成输出" }}</pre>
          </article></template
        >
        <p v-else class="empty">
          选择任务查看每台服务器的结果。输出以有界全量快照读取，不等待远端输出。
        </p>
        <p class="muted">
          取消、超时和退出仅关闭 SSH
          命令通道，不保证远端派生进程终止。需要时请自行核查远端进程。退出应用后不恢复批量任务。
        </p>
      </section>
    </div>
    <section v-show="section === 'history'" class="automation-card">
      <h2>长期监控规则</h2>
      <p class="muted">
        需要客户端持续运行、用户所选会话在线。每30 / 60 / 300秒采样，保留7 / 30
        /
        90天。不会自动连接主机；会话替换或重启后旧会话记录为缺失，请停止旧规则并为新会话开启规则。
      </p>
      <div class="monitor-form">
        <label
          >在线会话<select v-model="monitorSession">
            <option value="">手动选择主机</option>
            <option v-for="t in targets" :key="t.id" :value="t.id">
              {{ t.server.Name }} · {{ t.server.Host }} · {{ t.id }}
            </option>
          </select></label
        ><label
          >采样周期<select v-model.number="interval">
            <option v-for="n in [30, 60, 300]" :key="n" :value="n">
              {{ n }}秒
            </option>
          </select></label
        ><label
          >历史保留<select v-model.number="retention">
            <option v-for="n in [7, 30, 90]" :key="n" :value="n">
              {{ n }}天
            </option>
          </select></label
        ><button
          class="primary"
          :disabled="busy || !monitorSession"
          @click="enableMonitoring"
        >
          明确开启监控
        </button>
      </div>
      <p v-if="!rules.length" class="empty">
        尚未配置长期监控，系统不会自行开启。
      </p>
      <div v-for="r in rules" :key="r.ID" class="rule-row">
        <div>
          <strong>{{ r.Target.Name }} · {{ r.Target.Host }}</strong
          ><small
            >{{ r.IntervalSeconds }}秒 / {{ r.RetentionDays }}天 ·
            {{ r.Enabled ? "已开启" : "已停止" }} · 会话
            {{ r.Target.SessionID }}</small
          >
        </div>
        <button :disabled="busy" @click="toggleRule(r)">
          {{ r.Enabled ? "停止监控" : "开启监控" }}</button><button
          :disabled="busy"
          @click="removal = { ...r, Name: r.Target.Name, kind: 'rule' }"
        >
          删除规则与历史
        </button>
      </div>
      <h2>历史记录</h2>
      <div class="history-actions">
        <label
          >查看规则<select v-model="historyRule">
            <option value="">选择规则</option>
            <option v-for="r in rules" :key="r.ID" :value="r.ID">
              {{ r.Target.Name }} · {{ r.ID.slice(0, 8) }}
            </option>
          </select></label
        ><button
          :disabled="historyBusy || !historyRule"
          @click="readHistory(false)"
        >
          读取最新100条</button
        ><button
          :disabled="historyBusy || !history?.HasMore"
          @click="readHistory(true)"
        >
          更早100条
        </button>
      </div>
      <p class="muted">
        {{
          history?.Notice ||
          "每日全局最多1500条、512KiB，总计最多90个日文件；容量满时可能提前轮转。缺失不插值，不合成离线期间记录。"
        }}
      </p>
      <p v-if="history && !history.Points.length" class="empty">
        该时间段没有记录。
      </p>
      <div v-if="history?.Points.length" class="history-scroll">
        <table>
          <thead>
            <tr>
              <th>采样时间</th>
              <th>状态</th>
              <th>负载 1 / 5 / 15</th>
              <th>内存可用 / 总量（KiB）</th>
              <th>根磁盘使用 / 总量（KiB）</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(p, i) in history.Points" :key="`${p.At}-${i}`">
              <td>{{ time(p.At) }}</td>
              <td>{{ p.Missing || "已采样" }}</td>
              <td>{{ p.Missing ? "—" : p.Load?.join(" / ") || "—" }}</td>
              <td>
                {{
                  !p.Missing && p.MemoryTotal
                    ? `${p.MemoryAvailable} / ${p.MemoryTotal}`
                    : "—"
                }}
              </td>
              <td>{{ p.Missing ? "—" : p.Disk?.join(" / ") || "—" }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>
    <div
      v-if="preview"
      class="automation-overlay"
      @keydown.esc="!busy && (preview = null)"
    >
      <section
        ref="dialogElement"
        @keydown="trapDialog"
        role="dialog"
        aria-modal="true"
        aria-labelledby="operation-confirm-title"
        class="automation-dialog"
        tabindex="-1"
      >
        <h2 id="operation-confirm-title">二次确认：{{ preview.Name }}</h2>
        <p>
          已完成连接检查。以下为固定快照，后续编辑不会改变本次执行。确认有效期至
          {{ time(preview.ExpiresAt) }}。仅对连通成功的主机执行。
        </p>
        <ul>
          <li v-for="t in preview.Targets" :key="t.ServerID || t.SessionID">
            {{ t.Name }} · {{ t.User }}@{{ t.Host }}:{{ t.Port
            }}<small>服务器 {{ t.ServerID }} / 会话 {{ t.SessionID }}</small>
          </li>
        </ul>
        <div v-if="preview.Failures?.length" class="check-failures">
          <h3>未能连接，本次不会执行</h3>
          <ul>
            <li
              v-for="item in preview.Failures"
              :key="item.Target.ServerID || item.Target.Host"
            >
              {{ item.Target.Name }} · {{ item.Target.User }}@{{
                item.Target.Host
              }}:{{ item.Target.Port }}
              <small>{{ item.Error }}</small>
            </li>
          </ul>
        </div>
        <h3>即将执行的完整内容</h3>
        <pre>{{ preview.Body }}</pre>
        <p>
          单机超时
          {{ preview.TimeoutSeconds }}
          秒；并发3台。保持当前用户权限。取消或退出仅关闭通道，不保证远端派生进程终止。
        </p>
        <div class="dialog-actions">
          <button autofocus :disabled="busy" @click="preview = null">
            返回修改</button
          ><button class="danger" :disabled="busy" @click="execute">
            确认在以上主机执行
          </button>
        </div>
      </section>
    </div>
    <div v-if="removal" class="automation-overlay">
      <section
        ref="dialogElement"
        @keydown="trapDialog"
        role="dialog"
        aria-modal="true"
        aria-labelledby="automation-remove-title"
        class="automation-dialog"
      >
        <h2 id="automation-remove-title">确认删除 {{ removal.Name }}？</h2>
        <p>
          {{
            removal.kind === "script"
              ? "删除本地脚本不会影响已经创建的任务。"
              : "停止此规则并删除其历史记录；不会断开用户会话。"
          }}
        </p>
        <div class="dialog-actions">
          <button autofocus :disabled="busy" @click="removal = null">
            取消</button
          ><button class="danger" :disabled="busy" @click="removeConfirmed">
            确认删除
          </button>
        </div>
      </section>
    </div>
  </div>
</template>

<style scoped>
.automation-center {
  height: 100%;
  overflow: auto;
  container-type: inline-size;
  padding: clamp(14px, 2vw, 28px);
  color: var(--text);
  background: var(--canvas);
  font-size: 13px;
  line-height: 1.5;
  overflow-wrap: anywhere;
}
.automation-heading {
  display: flex;
  justify-content: space-between;
  gap: 12px;
  align-items: center;
  height: auto;
  padding: 0;
  font: inherit;
  background: transparent;
  border: none;
}
h1 {
  font-size: 23px;
  line-height: 1.3;
  margin: 0 0 5px;
}
.automation-heading p {
  margin: 0;
}
aside.automation-card {
  display: block;
  width: auto;
  align-self: start;
}
h2 small {
  display: inline-block;
  margin-left: 6px;
  color: var(--blue);
}
h2 {
  font-size: 15px;
  margin: 0 0 16px;
}
h3 {
  font-size: 13px;
}
p {
  line-height: 1.7;
}
small,
.muted,
.automation-heading p {
  color: var(--muted, #96a2b2);
}
small {
  display: block;
  overflow-wrap: anywhere;
  font-size: 12px;
}
.online-count {
  display: flex;
  align-items: center;
  gap: 12px;
  color: var(--muted);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
  font-size: 12px;
}
.online-count span:first-child {
  display: flex;
  align-items: center;
  gap: 7px;
  border-right: var(--border);
  padding-right: 12px;
  color: var(--text);
}
.online-count span:first-child::before {
  content: "";
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--muted);
}
.connected span:first-child::before {
  background: var(--green);
}
.automation-tabs {
  flex-direction: row;
  gap: 4px;
  border-top: none;
  border-bottom: var(--border);
  padding: 0;
  margin: 16px 0 18px;
}
.automation-tabs button {
  width: auto;
  padding: 10px 15px;
  border: 0;
  border-radius: 6px 6px 0 0;
  background: transparent;
}
.automation-tabs button[aria-pressed="true"] {
  background: transparent;
  box-shadow: inset 0 -2px var(--blue);
  font-weight: 600;
}
button,
input,
textarea,
select {
  font: inherit;
  color: inherit;
  border: var(--border);
  border-radius: 5px;
  background: var(--terminal);
  padding: 8px 10px;
}
input::placeholder,
textarea::placeholder {
  color: var(--muted);
  opacity: 1;
}
button {
  cursor: pointer;
  background: var(--raised);
  gap: 6px;
  min-height: 34px;
  padding: 6px 12px;
}
.automation-center button:where(:not(.primary, .danger)):enabled:hover {
  background: var(--hover);
  border-color: var(--blue);
}
button:disabled {
  opacity: 0.55;
  cursor: not-allowed;
}
button[aria-pressed="true"],
.chosen .script-name {
  color: var(--blue);
  border-color: var(--blue);
  background: var(--selected);
}
.automation-center :is(button, input, textarea, select, summary):focus-visible {
  outline: 2px solid var(--blue);
  outline-offset: 1px;
}
.automation-center button.primary {
  background: var(--blue);
  color: var(--on-accent);
  border-color: transparent;
}
.automation-center button.danger {
  background: var(--danger);
  color: var(--on-accent);
  border-color: transparent;
}
.automation-center button:is(.primary, .danger):enabled:hover {
  filter: brightness(0.9);
  border-color: var(--text);
}
.automation-grid {
  display: grid;
  grid-template-columns: minmax(220px, 0.7fr) minmax(350px, 2fr);
  gap: 18px;
}
.automation-card {
  border: var(--border);
  background: var(--surface);
  padding: 18px;
  border-radius: 10px;
  box-shadow: 0 2px 5px #081c3606;
  min-width: 0;
}
.card-heading,
.editor-actions,
.script-row,
.rule-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}
.card-heading h2 {
  margin: 0;
}
.card-heading {
  margin-bottom: 16px;
}
.script-row {
  padding: 8px 0;
  border-bottom: var(--border);
}
.script-name {
  text-align: left;
  flex: 1;
  overflow-wrap: anywhere;
}
.builtin-tag {
  margin-left: 8px;
  color: var(--muted);
  font-size: 12px;
  font-weight: 500;
}
.target-heading {
  margin: 8px 0 4px;
}
.target-actions {
  display: flex;
  gap: 8px;
}
.script-editor label {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin: 12px 0;
}
textarea,
pre {
  font:
    12px/1.7 ui-monospace,
    Consolas,
    monospace;
  tab-size: 2;
}
textarea {
  resize: vertical;
  min-height: 150px;
  height: clamp(180px, 28vh, 340px);
  padding: 12px;
  font-size: 13px;
  background: var(--canvas);
}
.editor-actions {
  flex-wrap: wrap;
  margin-bottom: 18px;
  padding-bottom: 18px;
  border-bottom: var(--border);
}
.editor-actions label {
  flex-direction: row;
  align-items: center;
  margin: 0;
}
.task-item,
.script-name {
  white-space: normal;
  overflow-wrap: anywhere;
}
.script-name {
  justify-content: flex-start;
}
summary {
  cursor: pointer;
  color: var(--blue);
}
.editor-actions input {
  width: 90px;
}
.script-editor .target-row {
  flex-direction: row;
  align-items: center;
  border-bottom: var(--border);
  padding: 10px 0;
}
.target-row input {
  width: 16px;
  height: 16px;
  flex-shrink: 0;
  accent-color: var(--blue);
}
.task-item {
  display: block;
  width: 100%;
  text-align: left;
  margin-top: 10px;
}
.task-item small {
  margin-top: 6px;
}
.result-row {
  margin-top: 20px;
  border-top: var(--border);
  padding-top: 16px;
}
pre {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  max-height: 360px;
  overflow: auto;
  background: var(--canvas);
  user-select: text;
  padding: 14px;
  border-radius: 5px;
}
.empty {
  padding: 16px;
  background: var(--canvas);
  border: 1px dashed var(--line);
  border-radius: 8px;
  color: var(--muted);
}
.library-empty {
  display: grid;
  justify-items: center;
  text-align: center;
  gap: 6px;
  padding: 24px 12px;
  font-size: 12px;
}
.library-empty strong {
  color: var(--text);
  font-size: 14px;
}
.library-empty svg {
  width: 28px;
  height: 28px;
  color: var(--blue);
  margin-bottom: 4px;
}
.automation-error {
  color: var(--danger);
  background: color-mix(in srgb, currentColor 8%, var(--surface));
  border-radius: 6px;
  padding: 10px 14px;
}
.monitor-form,
.history-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: end;
  gap: 12px;
  margin: 18px 0;
}
.monitor-form label,
.history-actions label {
  display: grid;
  gap: 8px;
  min-width: 120px;
}
.monitor-form select {
  max-width: 360px;
}
.rule-row {
  padding: 16px 0;
  border-top: var(--border);
}
.rule-row > div {
  flex: 1;
}
.rule-row small {
  margin-top: 6px;
}
.history-scroll {
  overflow: auto;
  max-height: 500px;
}
table {
  border-collapse: collapse;
  width: 100%;
  white-space: nowrap;
}
td,
th {
  padding: 12px;
  text-align: left;
  border-bottom: var(--border);
}
th {
  position: sticky;
  top: 0;
  background: var(--surface);
}
.automation-overlay {
  position: fixed;
  inset: 0;
  background: #050a12bd;
  z-index: 1000;
  display: grid;
  place-items: center;
  padding: 25px;
}
.automation-dialog {
  background: var(--surface);
  border: var(--border);
  border-radius: 8px;
  max-width: 850px;
  width: 100%;
  max-height: 90vh;
  overflow: auto;
  padding: 24px;
  box-shadow: 0 20px 80px #0008;
}
.automation-dialog li {
  padding: 8px 0;
  overflow-wrap: anywhere;
}
.check-failures {
  margin-top: 12px;
  padding: 10px 12px;
  border-radius: 6px;
  background: color-mix(in srgb, var(--danger) 8%, var(--surface));
}
.check-failures h3 {
  margin: 0 0 6px;
  color: var(--danger);
}
.dialog-actions {
  display: flex;
  justify-content: flex-end;
  gap: 12px;
  margin-top: 20px;
}
.monitor-form label,
.history-actions label,
.history-actions select {
  max-width: 100%;
}
.monitor-form select {
  width: 100%;
}
html[data-theme="light"] .automation-center {
  scrollbar-color: #aabacf transparent;
}
html[data-theme="light"] .automation-tabs button[aria-pressed="true"] {
  background: var(--selected);
  color: var(--blue);
}
html[data-theme="light"] .automation-card {
  box-shadow: 0 2px 6px #172f520a;
}
html[data-theme="light"] .automation-center :is(textarea, pre) {
  background: var(--canvas);
  color: var(--text);
  border: var(--border);
}
html[data-theme="light"] .history-scroll th {
  background: var(--raised);
}
html[data-theme="light"] .history-scroll tbody tr:hover {
  background: var(--hover);
}
html[data-theme="light"] .automation-overlay {
  background: #13294755;
}
html[data-theme="light"] .automation-dialog {
  box-shadow: 0 12px 35px #172f5224;
}
@container (max-width: 720px) {
  .automation-grid {
    grid-template-columns: minmax(0, 1fr);
  }
  aside.automation-card {
    max-height: 280px;
    overflow: auto;
  }
  .automation-heading {
    align-items: start;
    flex-direction: column;
  }
  .rule-row,
  .dialog-actions,
  .card-heading {
    flex-wrap: wrap;
  }
  .automation-tabs button {
    padding: 10px 8px;
  }
  .automation-card {
    padding: 14px;
  }
}
@container (max-width: 400px) {
  .automation-tabs button {
    flex: 1 0 auto;
    justify-content: center;
    padding: 10px 4px;
    font-size: 12px;
  }
  .automation-tabs svg {
    display: none;
  }
  .automation-tabs,
  .online-count {
    flex-wrap: wrap;
  }
}
</style>
