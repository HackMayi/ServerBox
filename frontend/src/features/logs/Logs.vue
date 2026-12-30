<script setup>
import { api as bridgeApi } from "../../bridge/client.ts";
import { computed, inject, nextTick, ref, shallowRef, watch } from "vue";
import {
  Download,
  Pause,
  Play,
  RefreshCw,
  Search,
  Trash2,
  Terminal,
} from "lucide-vue-next";

const { feedback } = inject("workspace");
const props = defineProps({
  id: String,
  active: Boolean,
  container: String,
  name: String,
});
const emit = defineEmits(["choose"]);
const api = () => bridgeApi;
const tail = ref(200),
  timestamps = ref(false),
  paused = ref(false),
  query = ref("");
const status = ref(""),
  failure = ref(""),
  saving = ref(false);
const viewport = ref(null),
  revision = ref(0),
  rows = shallowRef([]),
  dropped = ref(0);
const filtered = computed(() => {
  const term = query.value.trim().toLowerCase();
  return term
    ? rows.value.filter((row) => row.text.toLowerCase().includes(term))
    : rows.value;
});
const errorPattern =
  /\b(err(or)?s?|fatal|panic|exception|fail(ed|ure)?|critical)\b|错误|失败|异常/i;
const maxChars = 1024 * 1024;
let history = [],
  chars = 0,
  sequence = 0,
  partial = "",
  timer,
  decoder;
function row(text, key = sequence + 1) {
  return { text, key, error: errorPattern.test(text) };
}
function publish() {
  timer = undefined;
  rows.value = partial ? [...history, row(partial)] : history.slice();
  follow();
}
function append(text) {
  const parts = (partial + text).split("\n");
  partial = parts.pop();
  function push(line) {
    history.push(row(line, ++sequence));
    chars += line.length;
  }
  function splitLong(line) {
    while (line.length > 16384) {
      const end = /[\uD800-\uDBFF]/.test(line[16383]) ? 16383 : 16384;
      push(line.slice(0, end));
      line = line.slice(end);
    }
    return line;
  }
  for (const part of parts) push(splitLong(part.replace(/\r$/, "")));
  partial = splitLong(partial);
  let remove = 0;
  while (
    history.length - remove + Number(!!partial) > 3000 ||
    chars + partial.length > maxChars
  )
    chars -= history[remove++].text.length;
  if (remove) {
    history.splice(0, remove);
    dropped.value += remove;
  }
  timer ??= setTimeout(publish, 100);
}
function clear() {
  clearTimeout(timer);
  timer = undefined;
  history = [];
  chars = dropped.value = sequence = 0;
  partial = "";
  decoder = new TextDecoder();
  rows.value = [];
}
function follow() {
  nextTick(() => {
    const el = viewport.value;
    if (el && !paused.value) el.scrollTop = el.scrollHeight;
  });
}
watch([paused, query], follow);
watch(
  () => [
    props.id,
    props.active,
    props.container,
    tail.value,
    timestamps.value,
    revision.value,
  ],
  async (_, __, onCleanup) => {
    let cancelled = false,
      key;
    function stop() {
      if (key)
        api()
          .StopLogs(key)
          .catch(() => {});
      key = undefined;
    }
    onCleanup(() => {
      cancelled = true;
      clearTimeout(timer);
      stop();
    });
    clear();
    paused.value = false;
    failure.value = "";
    status.value = "未连接";
    if (!props.active || !props.container || !props.id) return;
    status.value = "连接中";
    try {
      key = await api().StartLogs(
        props.id,
        props.container,
        tail.value,
        timestamps.value,
      );
      if (cancelled) return;
      status.value = "跟随中";
      while (!cancelled) {
        const chunk = await api().ReadLogs(key);
        if (cancelled) return;
        if (!chunk) break;
        append(
          decoder.decode(
            Uint8Array.from(atob(chunk), (c) => c.charCodeAt(0)),
            { stream: true },
          ),
        );
      }
    } catch (err) {
      if (!cancelled) failure.value = String(err);
    } finally {
      stop();
      if (!cancelled) {
        append(decoder.decode());
        status.value = failure.value ? "读取失败" : "已结束";
      }
    }
  },
  { immediate: true },
);
async function download() {
  saving.value = true;
  const source = decoder;
  try {
    const saved = await api().SaveLogs(
      props.container,
      filtered.value.map((r) => r.text).join("\n") + "\n",
    );
    if (saved && source === decoder)
      feedback.value.show("保存成功", "日志已保存。", true);
  } catch (err) {
    if (source === decoder) feedback.value.show("保存日志失败", String(err));
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <section class="logs">
    <header>
      <Terminal :size="18" /> <strong>容器日志</strong>
      <span class="identity" :title="container">{{ name || container }}</span>
      <span role="status" :class="{ live: status === '跟随中' }">{{
        status
      }}</span>
      <button @click="emit('choose')">
        {{ container ? "添加容器" : "选择容器" }}
      </button>
    </header>
    <div v-if="!container" class="empty">
      请在 Docker 页面选择要查看日志的容器，可同时打开多个
    </div>
    <template v-else>
      <div class="tools">
        <label
          >尾行数<select v-model="tail">
            <option
              v-for="n in [0, 50, 200, 500, 1000, 2000]"
              :key="n"
              :value="n"
            >
              {{ n }}
            </option>
          </select></label
        >
        <label><input type="checkbox" v-model="timestamps" />时间戳</label>
        <button :aria-pressed="paused" @click="paused = !paused">
          <component :is="paused ? Play : Pause" :size="14" />{{
            paused ? "恢复滚动" : "暂停滚动"
          }}
        </button>
        <button title="重新连接" aria-label="重新连接" @click="revision++">
          <RefreshCw :size="15" />
        </button>
        <label class="search"
          ><Search :size="15" /><input
            type="search"
            v-model="query"
            aria-label="搜索日志"
            placeholder="搜索日志"
            maxlength="256"
        /></label>
        <button @click="clear"><Trash2 :size="14" />清空</button>
        <button
          :disabled="saving || !filtered.length"
          title="下载当前筛选结果"
          @click="download"
        >
          <Download :size="14" />下载
        </button>
      </div>
      <div v-if="failure" role="alert">{{ failure }}</div>
      <div
        ref="viewport"
        class="log-viewport"
        tabindex="0"
        aria-label="日志内容"
      >
        <div v-if="!filtered.length" class="empty">
          {{
            rows.length
              ? "没有匹配的日志"
              : status === "跟随中"
                ? "等待日志输出…"
                : "暂无日志"
          }}
        </div>
        <div
          v-for="item in filtered"
          :key="item.key"
          class="line"
          :class="{ error: item.error }"
        >
          <span>{{ item.key }}</span><code>{{ item.text }}</code>
        </div>
      </div>
      <footer>
        <span>{{ filtered.length }} / {{ rows.length }} 行</span
        ><span v-if="dropped">已淘汰 {{ dropped }} 行</span
        ><span v-if="paused">仍在接收，已暂停滚动</span>
      </footer>
    </template>
  </section>
</template>

<style scoped>
.logs {
  height: 100%;
  min-height: 0;
  min-width: 0;
  display: flex;
  flex-direction: column;
  container-type: inline-size;
  color-scheme: dark;
  background: #0d1117;
  color: #dce5ef;
  font:
    13px "Microsoft YaHei UI",
    sans-serif;
  --line: #2a3544;
  --accent: #79c6ff;
}
header,
.tools,
footer,
label,
button {
  display: flex;
  align-items: center;
  gap: 8px;
}
header,
.tools,
footer {
  padding: 10px 14px;
  border-bottom: 1px solid var(--line);
  background: #141b24;
}
header > svg,
.identity {
  color: var(--accent);
}
.identity {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}
.live {
  color: #67e2bb;
}
.tools,
footer {
  flex-wrap: wrap;
  color: #b3c1d3;
}
button,
select,
.search {
  box-sizing: border-box;
  height: 32px;
  border: 1px solid #384658;
  border-radius: 6px;
  padding: 0 9px;
  background: #1b2532;
  color: inherit;
  font: inherit;
}
button,
select,
input[type="checkbox"] {
  cursor: pointer;
  accent-color: var(--accent);
}
button:hover:enabled,
button[aria-pressed="true"] {
  color: var(--accent);
  border-color: var(--accent);
}
button:disabled {
  opacity: 0.5;
  cursor: default;
}
:focus-visible,
.search:focus-within {
  outline: 2px solid var(--accent);
  outline-offset: -2px;
}
.search {
  flex: 1 1 140px;
  min-width: 0;
  background: #0d1117;
}
.search input {
  width: 100%;
  min-width: 0;
  background: transparent;
  border: 0;
  outline: 0;
  color: #fff;
  font: inherit;
}
.log-viewport,
.empty {
  flex: 1;
  min-height: 0;
}
.log-viewport {
  overflow: auto;
  user-select: text;
  padding: 8px 0;
  font:
    13px/21px Consolas,
    monospace;
}
.empty {
  height: 100%;
  display: grid;
  place-items: center;
  color: #98a9bf;
}
.line {
  display: flex;
  border-left: 2px solid transparent;
  padding-right: 10px;
}
.line:hover {
  background: #1b2634;
}
.line span {
  flex: none;
  width: 7ch;
  text-align: right;
  margin-right: 12px;
  color: #899ab0;
  user-select: none;
}
code {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  min-width: 0;
  font: inherit;
}
.error,
[role="alert"] {
  background: #381d26;
  color: #ffacac;
  border-left-color: #ff7474;
}
[role="alert"] {
  padding: 8px 14px;
  overflow-wrap: anywhere;
}
footer {
  font-size: 12px;
  border-top: 1px solid var(--line);
  overflow-wrap: anywhere;
}
html[data-theme="light"] .logs {
  --line: inherit;
  --accent: var(--blue);
  color-scheme: light;
  background: var(--canvas);
  color: var(--text);
}
html[data-theme="light"] .logs :is(header, .tools, footer) {
  background: var(--surface);
  color: var(--text);
}
html[data-theme="light"] .logs .live {
  color: var(--green);
}
html[data-theme="light"] .logs :is(button, select, .search) {
  background: var(--raised);
  border-color: var(--line);
}
html[data-theme="light"] .logs button:hover:enabled {
  background: var(--hover);
  border-color: var(--blue);
}
html[data-theme="light"] .logs button[aria-pressed="true"] {
  background: var(--selected);
  border-color: var(--blue);
}
html[data-theme="light"] .logs .search input {
  color: var(--text);
}
html[data-theme="light"] .logs :is(.empty, .line span),
html[data-theme="light"] .logs input::placeholder {
  color: var(--muted);
}
html[data-theme="light"] .logs .line:hover {
  background: var(--hover);
}
html[data-theme="light"] .logs :is(.line.error, [role="alert"]) {
  background: color-mix(in srgb, var(--danger) 7%, var(--surface));
  color: var(--danger);
  border-left-color: var(--danger);
}
@container (max-width: 720px) {
  .search {
    flex-basis: calc(100% - 180px);
  }
  .tools {
    padding: 8px;
  }
}
</style>
