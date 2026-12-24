<script setup>
import { api as bridgeApi } from "../../bridge/client.ts";
import { computed, inject, ref, onMounted, watch, nextTick } from "vue";
import {
  Archive,
  LockKeyhole,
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
const secretInputType = "pass" + "word";
const { feedback } = inject("workspace");
const busy = ref(false),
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
      feedback.value.show("预览已失效", "当前配置已变化，请重新预览。");
    }
  },
  { deep: true },
);
async function run(task) {
  if (busy.value) return;
  busy.value = true;
  try {
    await task();
  } catch (e) {
    feedback.value.show("备份操作失败", String(e));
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
const selectedIDs = ref([]);
const includeCommands = ref(true);
const exportQuery = ref("");
const exportServers = computed(() => {
  const ids = new Set(selectedIDs.value);
  const byID = new Map(props.servers.map((s) => [s.ID, s]));
  function include(id) {
    const server = byID.get(id);
    if (server?.JumpID && !ids.has(server.JumpID)) {
      ids.add(server.JumpID);
      include(server.JumpID);
    }
  }
  selectedIDs.value.forEach(include);
  return props.servers.filter((s) => ids.has(s.ID));
});
const visibleServers = computed(() =>
  props.servers.filter((s) =>
    [s.Name, s.Host, s.User, s.Group || "默认分组"]
      .join(" ")
      .toLowerCase()
      .includes(exportQuery.value.trim().toLowerCase()),
  ),
);
const exportGroups = computed(() => {
  const groups = new Map();
  for (const server of props.servers) {
    const name = server.Group || "默认分组";
    if (!groups.has(name)) groups.set(name, []);
    groups.get(name).push(server);
  }
  const visible = new Set(visibleServers.value.map((s) => s.ID));
  return [...groups]
    .map(([name, servers]) => ({
      name,
      servers,
      visible: servers.filter((s) => visible.has(s.ID)),
      selected: servers.filter((s) => selectedIDs.value.includes(s.ID)).length,
    }))
    .filter((group) => group.visible.length);
});
function toggleExportGroup(group, checked) {
  const ids = new Set(selectedIDs.value);
  for (const server of group.servers) {
    if (checked) ids.add(server.ID);
    else ids.delete(server.ID);
  }
  selectedIDs.value = [...ids];
}
const exportCommands = computed(() =>
  includeCommands.value ? [...props.commands] : [],
);
function exportFile() {
  run(async () => {
    if (await api.BackupExport(exportCommands.value, [...selectedIDs.value]))
      feedback.value.show("导出成功", "已导出 JSON 备份。", true);
  });
}
const transfer = ref(""),
  phrase = ref(""),
  repeated = ref(""),
  includeFiles = ref(false),
  encrypted = ref(false);
function chooseTransfer(next) {
  transfer.value = next;
  phrase.value = repeated.value = "";
  includeFiles.value = false;
  if (next === "export" || next === "json") {
    selectedIDs.value = props.servers.map((s) => s.ID);
    includeCommands.value = true;
    exportQuery.value = "";
  }
}
async function showPreview(data, protectedFile) {
  if (!data) return;
  chooseTransfer("");
  preview.value = data;
  encrypted.value = protectedFile;
  mode.value = "merge";
  confirmed.value = false;
  await nextTick();
  panel.value?.focus();
}
function transferFile() {
  if (transfer.value !== "import" && !selectedIDs.value.length) return;
  if (transfer.value === "json") {
    exportFile();
    return;
  }
  run(async () => {
    const exporting = transfer.value === "export";
    if (exporting && phrase.value !== repeated.value) {
      feedback.value.show("请核对口令", "两次输入的迁移口令不一致。");
      return;
    }
    const secret = phrase.value;
    phrase.value = repeated.value = "";
    if (exporting) {
      if (
        await api.BackupExportEncrypted(
          exportCommands.value,
          secret,
          includeFiles.value,
          [...selectedIDs.value],
        )
      ) {
        chooseTransfer("");
        feedback.value.show(
          "已导出加密迁移包",
          "请将文件复制到新电脑，在此页面选择「导入迁移包」。",
          true,
        );
      }
    } else {
      await showPreview(
        await api.BackupOpenEncrypted(secret, [...props.commands]),
        true,
      );
    }
  });
}
function openFile(name = "") {
  run(async () =>
    showPreview(await api.BackupOpen(name, [...props.commands]), false),
  );
}
function restore() {
  if (!confirmed.value || !preview.value) return;
  run(async () => {
    const r = await api.BackupRestore(preview.value.Token, mode.value, [
      ...props.commands,
    ]);
    preview.value = null;
    emit("restored", r.Servers, r.Commands);
    feedback.value.show(
      "配置已恢复，现有会话保持不变",
      encrypted.value
        ? "已创建快照。首次连接请核对主机指纹，未随包迁移的凭据需另行配置。"
        : "已创建快照。请为导入项重新配置认证。",
      true,
    );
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
        <span class="version">{{ counts.服务器 }} 台服务器</span>
      </div>
      <div class="box">
        <div class="metrics">
          <div v-for="(value, key) in counts" :key="key">
            <b>{{ value }}</b>{{ key }}
          </div>
        </div>
      </div>
      <div class="box review" v-if="!preview">
        <h2><LockKeyhole />跨电脑迁移</h2>
        <div class="sub">
          加密迁移包（.sbx）包含服务器、分组、跳板、收藏、快捷命令、已保存的密码和粘贴的私钥。请使用独立的强口令，遗失后无法恢复。SSH
          Agent 和主机信任记录需在新电脑上配置。
        </div>
        <div class="actions">
          <button
            :disabled="busy"
            :aria-pressed="transfer === 'export'"
            @click="chooseTransfer('export')"
          >
            <Download />导出迁移包
          </button>
          <button
            :disabled="busy"
            :aria-pressed="transfer === 'import'"
            @click="chooseTransfer('import')"
          >
            <Upload />导入迁移包
          </button>
        </div>
        <form v-if="transfer" @submit.prevent="transferFile">
          <div v-if="transfer !== 'import'" class="export-selection">
            <div class="bar">
              <h2>选择导出的服务器</h2>
              <span class="sub"
                >已选 {{ selectedIDs.length }} / {{ servers.length }} 台</span
              >
            </div>
            <div class="actions">
              <input
                v-model="exportQuery"
                type="search"
                placeholder="搜索名称、地址或分组"
                aria-label="搜索导出服务器"
                :disabled="busy"
              />
              <button
                type="button"
                :disabled="busy"
                @click="selectedIDs = servers.map((s) => s.ID)"
              >
                全选
              </button>
              <button type="button" :disabled="busy" @click="selectedIDs = []">
                清空
              </button>
            </div>
            <div class="export-list">
              <div
                v-for="group in exportGroups"
                :key="group.name"
                class="export-group"
              >
                <label
                  class="export-group-heading"
                  :title="`选择或取消整个分组（${group.servers.length} 台，包含搜索隐藏的服务器）`"
                >
                  <input
                    type="checkbox"
                    :checked="group.selected === group.servers.length"
                    :indeterminate="
                      group.selected > 0 &&
                      group.selected < group.servers.length
                    "
                    :disabled="busy"
                    @change="toggleExportGroup(group, $event.target.checked)"
                  />
                  <strong>{{ group.name }}</strong>
                  <small
                    >{{ group.selected }} / {{ group.servers.length }} 台</small
                  >
                </label>
                <label
                  v-for="s in group.visible"
                  :key="s.ID"
                  :class="{ picked: selectedIDs.includes(s.ID) }"
                >
                  <input
                    v-model="selectedIDs"
                    type="checkbox"
                    :value="s.ID"
                    :disabled="busy"
                  />
                  <span
                    ><strong>{{ s.Name }}</strong
                    ><small
                      >{{ s.Group || "默认分组" }} · {{ s.User }}@{{
                        s.Host
                      }}:{{ s.Port }}</small
                    ></span
                  >
                </label>
              </div>
              <div v-if="!visibleServers.length" class="sub">
                没有匹配的服务器
              </div>
            </div>
            <div v-if="exportServers.length > selectedIDs.length" class="sub">
              为保留连接链路，将自动包含
              {{
                exportServers
                  .filter((s) => !selectedIDs.includes(s.ID))
                  .map((s) => s.Name)
                  .join("、")
              }}
              跳板服务器，实际导出 {{ exportServers.length }} 台。
            </div>
            <label
              ><input
                v-model="includeCommands"
                type="checkbox"
                :disabled="busy"
              />包含全部快捷命令（{{ commands.length }} 条）</label
            >
          </div>
          <div v-if="transfer !== 'json'" class="actions">
            <input
              v-model="phrase"
              :disabled="busy"
              :type="secretInputType"
              :autocomplete="
                transfer === 'export' ? `new-${secretInputType}` : 'off'
              "
              placeholder="迁移口令"
              aria-label="迁移口令"
              required
            />
            <input
              v-if="transfer === 'export'"
              v-model="repeated"
              :disabled="busy"
              :type="secretInputType"
              :autocomplete="`new-${secretInputType}`"
              placeholder="再次输入迁移口令"
              aria-label="再次输入迁移口令"
              required
            />
          </div>
          <label v-if="transfer === 'export' && counts.私钥路径"
            ><input
              v-model="includeFiles"
              type="checkbox"
              :disabled="busy"
            />选择本地私钥一起打包（仅包含与服务器路径匹配的所选文件）</label
          >
          <div class="actions">
            <button
              class="primary"
              :disabled="
                busy ||
                (transfer !== 'json' && !phrase) ||
                (transfer !== 'import' && !selectedIDs.length)
              "
              type="submit"
            >
              {{
                transfer === "export"
                  ? "加密并保存"
                  : transfer === "json"
                    ? "保存 JSON"
                    : "选择文件并预览"
              }}
            </button>
            <button type="button" :disabled="busy" @click="chooseTransfer('')">
              取消
            </button>
          </div>
        </form>
      </div>
      <div class="box" v-if="!preview && !transfer">
        <h2>普通 JSON 备份</h2>
        <div class="warning">
          <ShieldAlert />
          <div>
            JSON
            备份和历史快照均为明文，含私钥路径。快捷命令可能含密码或令牌，请妥善保管。<br />不含凭据库、主机信任记录或私钥文件。导入路径仅供核对，命令不会自动执行。
          </div>
        </div>
        <div class="actions">
          <button
            class="primary"
            :disabled="busy"
            @click="chooseTransfer('json')"
          >
            <Download />导出 JSON</button
          ><button :disabled="busy" @click="openFile()">
            <Upload />导入预览
          </button>
        </div>
      </div>
      <div role="status" class="feedback" v-if="busy">处理中…</div>
      <div class="box review" ref="panel" tabindex="-1" v-if="preview">
        <div class="bar">
          <h2>恢复预览</h2>
          <button :disabled="busy" @click="preview = null">取消</button>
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
              : "将移除现有列表及命令，快照无法恢复登录凭据。空列表会清空对应数据。"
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
.export-selection {
  padding: 16px;
  margin-bottom: 16px;
  border: var(--border);
  border-radius: 8px;
  background: var(--canvas);
  color: var(--text);
}
.export-list {
  max-height: 260px;
  overflow: auto;
  margin: 12px 0;
  padding: 4px;
  border: var(--border);
  border-radius: 7px;
  background: var(--surface);
}
.export-list label {
  padding: 10px;
  border-radius: 5px;
  color: var(--text);
}
.export-group + .export-group {
  border-top: var(--border);
  margin-top: 6px;
  padding-top: 6px;
}
.export-list .export-group-heading {
  background: var(--raised);
  gap: 10px;
}
.export-group-heading strong {
  flex: 1;
}
.export-group > label:not(.export-group-heading) {
  padding-left: 24px;
}
.export-list label:hover {
  background: var(--hover);
}
.export-list label.picked {
  background: var(--selected);
}
.export-list span {
  min-width: 0;
}
.export-list small {
  display: block;
  color: var(--muted);
  font-size: 12px;
}
.export-selection input[type="checkbox"] {
  width: 17px;
  height: 17px;
  flex: none;
  accent-color: var(--blue);
}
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
form .actions + .actions {
  margin-top: 12px;
}
form input:not([type="checkbox"]) {
  flex: 1 1 180px;
  min-width: 0;
  padding: 10px 12px;
  background: var(--canvas, #0c121b);
  color: inherit;
  font: inherit;
  border: 1px solid var(--line, #364961);
  border-radius: 6px;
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
