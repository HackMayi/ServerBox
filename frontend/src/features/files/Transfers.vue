<script>
const panels = new Map();
let dropRegistered = false;
function registerPanel(panel, handler) {
  panels.set(panel, handler);
  if (!dropRegistered) {
    // WebView2 resolves native files through OnFileDrop. OnFileDropOff also
    // removes Go's listener, so keep this bridge alive for the window lifetime.
    window.runtime.OnFileDrop(() => {}, false);
    dropRegistered = true;
    window.runtime.EventsOn("sftp:drop", (x, y, token) => {
      const target = document
        .elementFromPoint(x, y)
        ?.closest(".files[data-session]");
      panels.get(target)?.(target.dataset.session, token);
    });
  }
  return () => panels.delete(panel);
}
</script>
<script setup>
import { api as bridgeApi } from "../../bridge/client.ts";
import { computed, inject, ref, watch, onMounted, onBeforeUnmount } from "vue";
import {
  Upload,
  Download,
  ListChecks,
  X,
  RotateCcw,
  Ban,
} from "lucide-vue-next";
const { feedback } = inject("workspace");
const props = defineProps({
  id: String,
  dir: String,
  selected: { type: Array, default: () => [] },
  active: Boolean,
  online: Boolean,
});
const emit = defineEmits(["refresh", "count"]);
const bar = ref(null),
  dialog = ref(null),
  tasks = ref([]),
  busy = ref(false),
  error = ref("");
const labels = {
  queued: "等待中",
  running: "传输中",
  cancelling: "取消中",
  cancelled: "已取消",
  failed: "失败",
  done: "已完成",
};
const pending = (t) => ["queued", "running", "cancelling"].includes(t.state);
const count = computed(() => tasks.value.filter(pending).length);
watch(count, (n) => emit("count", n));
const failed = computed(
  () => tasks.value.filter((t) => t.state === "failed").length,
);
const ready = computed(
  () =>
    props.active &&
    props.online &&
    props.id &&
    props.dir?.startsWith("/") &&
    !busy.value,
);
const api = () => bridgeApi;
const percent = (t) =>
  t.state === "done"
    ? 100
    : t.total
      ? Math.min(99, Math.floor((t.done / t.total) * 100))
      : 0;
function bytes(n) {
  const i = Math.min(4, Math.floor(Math.log2(Math.max(1, n)) / 10));
  return `${(n / 1024 ** i).toFixed(i ? 1 : 0)} ${["B", "KiB", "MiB", "GiB", "TiB"][i]}`;
}
let timer,
  unregister,
  epoch = 0,
  request = 0;
function show() {
  if (props.active && dialog.value && !dialog.value.open)
    dialog.value.showModal();
}
async function sync(force = false) {
  clearTimeout(timer);
  const version = ++request;
  if (
    !props.id ||
    !props.online ||
    (!props.active && !count.value && !busy.value && !force)
  )
    return;
  try {
    const next = await api().SFTPTasks(props.id);
    if (version !== request) return;
    const completed = new Set(
      tasks.value.filter((t) => t.state === "done").map((t) => t.id),
    );
    tasks.value = next;
    if (
      next.some(
        (t) =>
          t.upload &&
          t.state === "done" &&
          !completed.has(t.id) &&
          t.dir === props.dir,
      )
    )
      emit("refresh");
    if (count.value) timer = setTimeout(sync, props.active ? 300 : 1500);
  } catch (e) {
    if (version === request) {
      error.value = String(e);
      timer = setTimeout(sync, 2000);
    }
  }
}
async function invoke(operation, open = false) {
  if (busy.value) return;
  const version = epoch;
  busy.value = true;
  error.value = "";
  try {
    const result = await operation();
    if (version === epoch && open && result) show();
  } catch (e) {
    if (version === epoch) feedback.value.show("传输操作失败", String(e));
  } finally {
    if (version === epoch) {
      busy.value = false;
      sync(true);
    }
  }
}
function upload(token) {
  if (!ready.value) return;
  invoke(
    () =>
      token
        ? api().SFTPUploadDrop(props.id, props.dir, token)
        : api().SFTPUploadBatch(props.id, props.dir),
    true,
  );
}
function download() {
  if (ready.value && props.selected.length)
    invoke(
      () => api().SFTPDownloadBatch(props.id, props.dir, [...props.selected]),
      true,
    );
}
function action(id, type) {
  invoke(() => api().SFTPTaskAction(props.id, id, type));
}
watch(
  () => [props.id, props.online],
  () => {
    epoch++;
    busy.value = false;
    tasks.value = [];
    error.value = "";
    dialog.value?.close();
  },
  { flush: "sync" },
);
watch(
  () => [props.id, props.online, props.active],
  () => {
    if (!props.active) dialog.value?.close();
    sync();
  },
  { immediate: true },
);
onMounted(() => {
  const panel = bar.value.closest(".files[data-session]");
  if (panel)
    unregister = registerPanel(panel, (id, token) => {
      if (id === props.id && token) upload(token);
    });
});
onBeforeUnmount(() => {
  epoch++;
  request++;
  clearTimeout(timer);
  unregister?.();
  dialog.value?.close();
});
</script>
<template>
  <div ref="bar" class="transfer-bar">
    <button
      :disabled="!ready"
      title="选择多个文件，或拖入文件面板上传"
      @click="upload()"
    >
      <Upload />上传
    </button>
    <button
      :disabled="!ready || !selected.length"
      title="将选中文件下载到本地目录"
      @click="download"
    >
      <Download />下载<span v-if="selected.length">{{ selected.length }}</span>
    </button>
    <button
      class="summary"
      :class="{ warn: failed || error }"
      @click="show"
      aria-haspopup="dialog"
    >
      <ListChecks />任务<span v-if="count || failed || error" role="status">{{
        count || (failed ? `${failed} 失败` : "!")
      }}</span>
    </button>
  </div>
  <Teleport to="body">
    <dialog
      ref="dialog"
      class="transfer-list"
      aria-label="SFTP 传输任务"
      @keydown.stop
    >
      <header>
        <strong>传输任务</strong
        ><span>{{ count }} 进行中 · {{ tasks.length }} 项</span>
        <button
          :disabled="busy || tasks.length === count"
          @click="action('', 'clear')"
        >
          清除已结束
        </button>
        <button aria-label="关闭任务列表" autofocus @click="dialog.close()">
          <X />
        </button>
      </header>
      <p v-if="error" class="warn" role="alert">{{ error }}</p>
      <section v-if="tasks.length" aria-label="任务列表">
        <article v-for="t in tasks" :key="t.id">
          <div class="line">
            <component
              :is="t.upload ? Upload : Download"
              :aria-label="t.upload ? '上传' : '下载'"
            />
            <bdi :title="t.name">{{ t.name }}</bdi><span
              :class="{
                warn: t.state === 'failed',
                success: t.state === 'done',
              }"
              >{{ labels[t.state] }}</span
            >
            <button
              v-if="pending(t)"
              :disabled="busy || t.state === 'cancelling'"
              @click="action(t.id, 'cancel')"
            >
              <Ban />取消
            </button>
            <button
              v-else-if="t.state !== 'done'"
              :disabled="busy || !online"
              @click="action(t.id, 'retry')"
            >
              <RotateCcw />重试
            </button>
          </div>
          <div class="line meta">
            <bdi :title="t.dir">{{ t.dir }}</bdi><span
              v-if="t.state === 'running'"
              >{{ bytes(t.speed) }}/s</span
            ><span
              >{{ bytes(t.done) }} /
              {{
                t.state === "queued" && !t.upload ? "—" : bytes(t.total)
              }}</span
            ><span>{{ percent(t) }}%</span>
          </div>
          <progress
            :value="percent(t)"
            max="100"
            :aria-label="`${t.name} 传输进度`"
          />
          <div v-if="t.error" class="warn" role="alert">{{ t.error }}</div>
        </article>
      </section>
      <p v-else-if="!error">暂无任务。可将本地文件拖入文件面板上传。</p>
    </dialog>
  </Teleport>
</template>
<style scoped>
.transfer-bar,
.line,
header,
button {
  display: flex;
  align-items: center;
  gap: 6px;
}
.transfer-bar {
  box-sizing: border-box;
  height: 34px;
  min-width: 0;
  padding: 0 8px;
  background: var(--surface);
  border-top: 1px solid var(--line);
  overflow-x: auto;
  scrollbar-width: none;
}
button {
  flex: none;
  height: 28px;
  padding: 0 7px;
  border: 0;
  border-radius: 5px;
  background: transparent;
  color: var(--text);
  font: inherit;
  white-space: nowrap;
  cursor: pointer;
}
button:disabled {
  opacity: 0.5;
  cursor: default;
}
button:enabled:hover,
button:focus-visible {
  background: var(--hover);
  color: var(--text);
}
button:focus-visible {
  outline: 2px solid var(--blue);
  outline-offset: -2px;
}
svg {
  width: 15px;
  height: 15px;
  flex: none;
}
.summary,
header strong + span {
  margin-left: auto;
}
.summary,
.line > svg {
  color: var(--blue);
}
.transfer-list {
  box-sizing: border-box;
  width: min(560px, 92vw);
  max-height: 76vh;
  margin: auto;
  padding: 0;
  border: 1px solid var(--line);
  border-radius: 10px;
  color: var(--text);
  background: var(--canvas);
  font-size: 13px;
  line-height: 1.5;
  box-shadow: 0 16px 48px #0008;
  --wails-draggable: no-drag;
}
.transfer-list[open] {
  display: flex;
  flex-direction: column;
}
.transfer-list::backdrop {
  background: #05090e99;
}
html[data-theme="light"] .transfer-list {
  box-shadow: 0 16px 48px color-mix(in srgb, var(--text) 18%, transparent);
}
html[data-theme="light"] .transfer-list::backdrop {
  background: rgb(5 9 14 / 28%);
}
header {
  padding: 10px 12px;
  background: var(--surface);
  border-bottom: 1px solid var(--line);
}
header strong {
  font-size: 15px;
}
header span,
.meta,
p {
  color: var(--muted);
  font-size: 12px;
  font-variant-numeric: tabular-nums;
}
section {
  overflow: auto;
  scrollbar-width: thin;
}
article {
  padding: 12px 16px;
  user-select: text;
}
article + article {
  border-top: 1px solid var(--line);
}
.line {
  gap: 10px;
  min-height: 28px;
}
bdi {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  white-space: pre;
  text-overflow: ellipsis;
}
progress {
  display: block;
  width: 100%;
  height: 6px;
  accent-color: var(--green);
}
p {
  margin: 22px;
  text-align: center;
}
.warn {
  color: var(--danger);
  overflow-wrap: anywhere;
}
article .warn[role] {
  margin-top: 6px;
}
.success {
  color: var(--green);
}
</style>
