<script setup>
import { api as bridgeApi } from "../../bridge/client.ts";
import { computed, ref, onMounted, watch, nextTick } from "vue";
import {
  Archive,
  Download,
  Upload,
  History,
  ShieldAlert,
  RefreshCw,
  Star,
} from "lucide-vue-next";
const props = defineProps({
  servers: { type: Array, required: true },
  commands: { type: Array, required: true },
});
const emit = defineEmits(["restored"]);
const api = bridgeApi;
const busy = ref(false),
  notice = ref(""),
  error = ref(""),
  historyError = ref(""),
  snapshots = ref([]),
  preview = ref(null),
  mode = ref("merge"),
  confirmed = ref(false),
  panel = ref(null);
const counts = computed(() => ({
  服务器: props.servers.length,
  分组: new Set(props.servers.map((s) => s.Group || "默认分组")).size,
  收藏: props.servers.filter((s) => s.Favorite).length,
  私钥路径: props.servers.filter(
    (s) => s.Key && !s.Key.startsWith("serverbox:dpapi:"),
  ).length,
  快捷命令: props.commands.length,
}));
const result = computed(() => {
  const p = preview.value;
  if (!p) return null;
  const merge = mode.value === "merge";
  const skippedS = p.DuplicateServers + (merge ? p.ExistingServers : 0),
    skippedC = p.DuplicateCommands + (merge ? p.ExistingCommands : 0);
  return {
    skippedS,
    skippedC,
    servers:
      p.Data.Servers.length - skippedS + (merge ? props.servers.length : 0),
    commands:
      p.Data.Commands.length - skippedC + (merge ? props.commands.length : 0),
  };
});
watch(
  () => [props.servers, props.commands],
  () => {
    if (preview.value) {
      preview.value = null;
      notice.value = "当前配置已变化，请重新预览。";
    }
  },
  { deep: true },
);
async function run(task) {
  if (busy.value) return;
  busy.value = true;
  notice.value = error.value = "";
  try {
    await task();
  } catch (e) {
    error.value = String(e);
  } finally {
    busy.value = false;
  }
}
async function refresh() {
  historyError.value = "";
  try {
    snapshots.value = await api.BackupHistory();
  } catch (e) {
    historyError.value = "读取快照失败：" + String(e);
  }
}
onMounted(() => run(refresh));
function exportFile() {
  run(async () => {
    if (await api.BackupExport([...props.commands]))
      notice.value = "已导出 JSON 备份。";
  });
}
function openFile(name = "") {
  run(async () => {
    const p = await api.BackupOpen(name, [...props.commands]);
    if (!p) return;
    preview.value = p;
    mode.value = "merge";
    confirmed.value = false;
    await nextTick();
    panel.value?.focus();
  });
}
function restore() {
  if (!confirmed.value || !preview.value) return;
  run(async () => {
    const r = await api.BackupRestore(preview.value.Token, mode.value, [
      ...props.commands,
    ]);
    preview.value = null;
    emit("restored", r.Servers, r.Commands);
    notice.value = "已恢复服务器配置并创建快照。请为导入项重新配置认证。";
    await refresh();
  });
}
function localTime(name) {
  return new Date(
    name.replace(
      /^(\d{4})(\d{2})(\d{2})T(\d{2})(\d{2})(\d{2}).*/,
      "$1-$2-$3T$4:$5:$6Z",
    ),
  ).toLocaleString("zh-CN", { hour12: false });
}
</script>
<template>
  <div class="backup" :aria-busy="busy">
    <div class="sheet">
      <div class="bar">
        <h2><Archive />备份与恢复</h2>
        <span class="version">JSON · v1</span>
      </div>
      <div class="box">
        <div class="metrics">
          <div v-for="(value, key) in counts" :key="key">
            <b>{{ value }}</b>{{ key }}
          </div>
        </div>
        <div class="warning">
          <ShieldAlert />
          <div>
            备份和快照均为明文，含私钥路径。快捷命令可能含密码或令牌，请妥善保管。<br />不含凭据库、主机信任记录或私钥文件。导入路径仅供核对，命令不会自动执行。
          </div>
        </div>
        <div class="actions">
          <button class="primary" :disabled="busy" @click="exportFile">
            <Download />导出 JSON</button
          ><button :disabled="busy" @click="openFile()">
            <Upload />导入预览
          </button>
        </div>
      </div>
      <div role="status" class="feedback" v-if="notice || busy">
        {{ busy ? "处理中…" : notice }}
      </div>
      <div role="alert" class="err" v-if="error">{{ error }}</div>
      <div class="box review" ref="panel" tabindex="-1" v-if="preview">
        <div class="bar">
          <h2>恢复预览</h2>
          <button
            :disabled="busy"
            @click="
              preview = null;
              error = '';
            "
          >
            取消
          </button>
        </div>
        <div class="sub">
          {{ preview.Source }} ·
          {{ new Date(preview.Data.CreatedAt).toLocaleString("zh-CN") }}
        </div>
        <details>
          <summary>
            服务器 {{ preview.Data.Servers.length }} 台 · 文件内重复
            {{ preview.DuplicateServers }} · 本地已有
            {{ preview.ExistingServers }}
          </summary>
          <div class="list">
            <div v-for="(s, i) in preview.Data.Servers" :key="i">
              <Star v-if="s.Favorite" /> {{ s.Group || "默认分组" }} /
              {{ s.Name }} · {{ s.User }}@{{ s.Host }} · 端口 {{ s.Port }}
              <div class="sub" v-if="s.KeyPath">
                路径提示（不启用） {{ s.KeyPath }}
              </div>
            </div>
          </div>
        </details>
        <details>
          <summary>
            命令 {{ preview.Data.Commands.length }} 条 · 文件内重复
            {{ preview.DuplicateCommands }} · 本地已有
            {{ preview.ExistingCommands }}
          </summary>
          <div class="list mono">
            <div v-for="(c, i) in preview.Data.Commands" :key="i">{{ c }}</div>
          </div>
        </details>
        <div class="sub">
          按地址、端口和用户名识别服务器，命令按原文匹配。文件内重复项仅取首条。
        </div>
        <div class="actions">
          <button
            v-for="(text, key) in { merge: '合并', replace: '替换' }"
            :key="key"
            :aria-pressed="mode === key"
            :disabled="busy"
            @click="
              mode = key;
              confirmed = false;
            "
          >
            {{ text }}
          </button>
        </div>
        <div :class="{ err: mode === 'replace' }">
          {{
            mode === "merge"
              ? "保留全部本地配置，跳过本地已有项。"
              : "将移除现有列表及命令，所有导入项都需重新认证。空列表会清空对应数据。"
          }}
        </div>
        <div>
          跳过 {{ result.skippedS }} 台服务器、{{ result.skippedC }}
          条命令。恢复后共
          <strong
            >{{ result.servers }} 台服务器、{{ result.commands }} 条命令</strong
          >。
        </div>
        <label
          ><input
            type="checkbox"
            v-model="confirmed"
            :disabled="busy"
          />我已核对内容，确认先创建快照再{{
            mode === "merge" ? "合并" : "替换"
          }}</label
        >
        <button
          :class="mode === 'merge' ? 'primary' : 'dangerous'"
          :disabled="!confirmed || busy"
          @click="restore"
        >
          确认{{ mode === "merge" ? "合并" : "替换" }}
        </button>
      </div>
      <div class="bar">
        <h2><History />历史快照</h2>
        <button :disabled="busy" @click="run(refresh)">
          <RefreshCw />刷新
        </button>
      </div>
      <div class="sub">
        每次恢复前自动保存到本机。历史恢复也会重新去重，无法恢复私钥绑定和凭据。
      </div>
      <div v-if="historyError" role="alert" class="err">{{ historyError }}</div>
      <div v-else-if="!snapshots.length && !busy" class="empty">暂无快照</div>
      <div class="bar item" v-for="name in snapshots" :key="name">
        <span :title="name">{{ localTime(name) }}</span><button
          :disabled="busy"
          @click="openFile(name)"
        >
          预览恢复
        </button>
      </div>
    </div>
  </div>
</template>
<style scoped>
.backup {
  container-type: inline-size;
  width: 100%;
  height: 100%;
  min-height: 0;
  min-width: 0;
  overflow: auto;
  background: #0d1117;
  color: #e6edf3;
  font:
    14px/1.65 "Segoe UI",
    "Microsoft YaHei UI",
    sans-serif;
  overflow-wrap: anywhere;
  color-scheme: dark;
}
.sheet {
  max-width: 1040px;
  margin: auto;
  padding: clamp(16px, 4cqw, 40px);
}
.bar,
h2,
.actions,
label,
.warning,
button {
  display: flex;
  align-items: center;
  gap: 10px;
}
.bar {
  justify-content: space-between;
  margin-bottom: 10px;
}
h2 {
  margin: 0;
  font-size: 16px;
  font-weight: 600;
}
.sheet > .bar:first-child h2 {
  font-size: 21px;
}
h2 svg,
.feedback,
.version {
  color: #75bcff;
}
.version,
.mono,
b,
.item span {
  font-family: Consolas, monospace;
}
.version {
  font-size: 13px;
}
.box {
  background: #131b25;
  border: 1px solid #2b394a;
  border-radius: 10px;
  padding: 22px;
  margin: 16px 0 26px;
}
.metrics {
  display: grid;
  grid-template-columns: repeat(5, 1fr);
  text-align: center;
  color: #acbbcf;
  font-size: 13px;
}
.metrics > div + div {
  border-left: 1px solid #2c394b;
}
b {
  display: block;
  font-size: 26px;
  color: #ecf5ff;
  font-weight: 500;
  line-height: 1.3;
}
.warning {
  align-items: flex-start;
  margin: 22px 0 16px;
  border-top: 1px solid #2b394a;
  padding-top: 16px;
  color: #e9c487;
  font-size: 13px;
}
svg {
  width: 17px;
  height: 17px;
  flex: none;
}
.warning svg {
  margin-top: 3px;
}
.actions {
  flex-wrap: wrap;
}
.actions button {
  min-width: 115px;
}
button {
  background: #1b2838;
  color: #daebff;
  border: 1px solid #364961;
  border-radius: 6px;
  padding: 8px 15px;
  min-height: 40px;
  cursor: pointer;
  justify-content: center;
  font: inherit;
}
button:hover:enabled {
  filter: brightness(1.2);
}
button:disabled {
  opacity: 0.5;
  cursor: default;
}
button.primary {
  background: #78bdff;
  border-color: #78bdff;
  color: #091928;
  font-weight: 600;
}
button.dangerous {
  background: #a22e3c;
  border-color: #e87883;
  color: white;
}
button[aria-pressed="true"] {
  background: #173552;
  border-color: #68aff8;
  color: #a9d7ff;
}
button:focus-visible,
summary:focus-visible,
input:focus-visible {
  outline: 2px solid #92d1ff;
  outline-offset: 3px;
}
.sub,
.empty {
  color: #a7b6ca;
  font-size: 13px;
}
.empty {
  border: 1px dashed #314056;
  border-radius: 8px;
  text-align: center;
  padding: 24px;
  margin-top: 16px;
}
.item {
  border-bottom: 1px solid #263344;
  padding: 10px 0;
  margin: 0;
}
.item button {
  color: #8ac8ff;
  background: transparent;
  border-color: transparent;
}
.item button:hover {
  background: #18273a;
}
.review {
  border-color: #41658c;
  outline: none;
}
.review > * + * {
  margin-top: 12px;
}
.review input[type="checkbox"] {
  width: 17px;
  height: 17px;
  flex: none;
  accent-color: #78bdff;
}
label,
summary {
  cursor: pointer;
  padding: 8px 0;
}
details {
  border-bottom: 1px solid #314056;
}
.list {
  user-select: text;
  max-height: 200px;
  overflow: auto;
  background: #0c121b;
  white-space: pre-wrap;
}
.list > div {
  padding: 8px 12px;
  border-top: 1px solid #263344;
}
.list svg {
  color: #ffcb69;
  vertical-align: middle;
}
.err {
  color: #ff9b99;
}
.sheet > .err,
.feedback {
  margin-bottom: 18px;
  user-select: text;
}
html[data-theme="light"] .backup {
  color-scheme: light;
  background: var(--canvas);
  color: var(--text);
}
html[data-theme="light"]
  .backup
  :is(h2 svg, .feedback, .version, .item button) {
  color: var(--blue);
}
html[data-theme="light"] .backup .box {
  background: var(--surface);
}
html[data-theme="light"]
  .backup
  :is(
    .box,
    .metrics > div + div,
    .warning,
    .empty,
    .item,
    details,
    .list > div
  ) {
  border-color: var(--line);
}
html[data-theme="light"] .backup :is(.metrics, .sub, .empty) {
  color: var(--muted);
}
html[data-theme="light"] .backup b {
  color: var(--text);
}
html[data-theme="light"] .backup :is(.warning, .list svg) {
  color: var(--warning);
}
html[data-theme="light"] .backup button:where(:not(.item button)) {
  background: var(--raised);
  color: var(--text);
  border-color: var(--line);
}
html[data-theme="light"] .backup button:where(:hover:enabled) {
  filter: none;
  background: var(--hover);
}
html[data-theme="light"] .backup button.primary {
  background: var(--blue);
  border-color: var(--blue);
  color: var(--on-accent);
}
html[data-theme="light"] .backup button.dangerous {
  background: var(--danger);
  border-color: var(--danger);
  color: white;
}
html[data-theme="light"] .backup button:is(.primary, .dangerous):hover:enabled {
  filter: brightness(0.92);
}
html[data-theme="light"] .backup button[aria-pressed="true"] {
  background: var(--selected);
  border-color: var(--blue);
  color: var(--blue);
}
html[data-theme="light"] .backup :focus-visible {
  outline-color: var(--blue);
}
html[data-theme="light"] .backup .box.review {
  border-color: var(--blue);
}
html[data-theme="light"] .backup .review input[type="checkbox"] {
  accent-color: var(--blue);
}
html[data-theme="light"] .backup .list {
  background: var(--canvas);
}
html[data-theme="light"] .backup .err {
  color: var(--danger);
}
@container (max-width:580px) {
  .box {
    padding: 14px;
  }
  .metrics {
    font-size: 12px;
  }
  b {
    font-size: 21px;
  }
  .actions button {
    flex: 1;
  }
  .warning {
    gap: 6px;
  }
  .sheet {
    padding: 14px;
  }
  .review {
    font-size: 13px;
  }
}
</style>
