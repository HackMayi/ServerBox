<script setup>
import { api as bridgeApi } from "../../bridge/client.ts";
import {
  computed,
  inject,
  ref,
  nextTick,
  onMounted,
  onBeforeUnmount,
  watch,
} from "vue";
import { activeTheme } from "../../shared/theme/theme.js";
import { FileCode2, X, Save } from "lucide-vue-next";

const props = defineProps({
  id: { type: String, required: true },
  path: { type: String, required: true },
});
const emit = defineEmits(["close", "saved"]);
const { feedback } = inject("workspace");
// Keep this buffer bound to the target it opened, even if the active tab changes.
const { id, path } = props;
const dialog = ref(null),
  host = ref(null),
  confirm = ref(null);
const busy = ref("正在读取…"),
  error = ref(""),
  backup = ref("");
const dirty = ref(false),
  ready = ref(false),
  eol = ref("LF");
const file = path.split("/").pop().toLowerCase();
const ext = file.split(".").pop();
const formats = new Map([
  ["yaml", ["yaml", "yml"]],
  ["ini", ["ini", "env", "properties", "service", "conf", "cfg", "toml"]],
  ["shell", ["sh", "bash", "bashrc", "zsh", "zshrc", "profile"]],
  ["javascript", ["js", "mjs", "json", "jsonc"]],
  ["python", ["py"]],
  ["xml", ["xml", "svg"]],
  ["go", ["go"]],
  ["sql", ["sql"]],
  ["dockerfile", ["dockerfile"]],
]);
const language =
  [...formats].find(([, extensions]) => extensions.includes(ext))?.[0] ??
  "plaintext";
const grammars = {
  yaml: () => import("monaco-editor/languages/definitions/yaml/register.js"),
  ini: () => import("monaco-editor/languages/definitions/ini/register.js"),
  shell: () => import("monaco-editor/languages/definitions/shell/register.js"),
  javascript: () =>
    import("monaco-editor/languages/definitions/javascript/register.js"),
  python: () =>
    import("monaco-editor/languages/definitions/python/register.js"),
  xml: () => import("monaco-editor/languages/definitions/xml/register.js"),
  go: () => import("monaco-editor/languages/definitions/go/register.js"),
  sql: () => import("monaco-editor/languages/definitions/sql/register.js"),
  dockerfile: () =>
    import("monaco-editor/languages/definitions/dockerfile/register.js"),
};
let editor,
  model,
  version,
  baseline,
  pending,
  disposed = false;

const monacoTheme = computed(() =>
  activeTheme.value === "light" ? "vs" : "vs-dark",
);
watch(monacoTheme, (theme) => editor?.updateOptions({ theme }));

async function load() {
  busy.value = "正在读取…";
  error.value = "";
  try {
    const doc = await bridgeApi.EditorOpen(id, path);
    if (disposed) return;
    const [monaco, worker] = await Promise.all([
      import("monaco-editor/editor/editor.api.js"),
      import("monaco-editor/editor/editor.worker.js?worker"),
      grammars[language]?.(),
    ]);
    if (disposed) return;
    window.MonacoEnvironment = { getWorker: () => new worker.default() };
    const next = monaco.editor.createModel(doc.text, language);
    try {
      if (editor) editor.setModel(next);
      else
        editor = monaco.editor.create(host.value, {
          model: next,
          automaticLayout: true,
          theme: monacoTheme.value,
          ariaLabel: path,
          fontFamily: "Consolas, monospace",
          fontSize: 14,
          lineHeight: 22,
          minimap: { enabled: false },
          scrollBeyondLastLine: false,
          padding: { top: 12 },
          renderWhitespace: "selection",
          tabSize: 2,
        });
    } catch (e) {
      next.dispose();
      throw e;
    }
    model?.dispose();
    model = next;
    version = doc.version;
    baseline = model.getAlternativeVersionId();
    dirty.value = false;
    backup.value = "";
    eol.value = model.getEOL() === "\r\n" ? "CRLF" : "LF";
    model.onDidChangeContent(() => {
      dirty.value = model.getAlternativeVersionId() !== baseline;
      eol.value = model.getEOL() === "\r\n" ? "CRLF" : "LF";
    });
    ready.value = true;
    busy.value = "";
    await nextTick();
    if (!disposed) editor.focus();
  } catch (e) {
    error.value = `打开失败 · ${e}`;
  } finally {
    busy.value = "";
  }
}

async function save() {
  if (busy.value || !dirty.value || confirm.value?.open) return;
  const restoreFocus = editor.hasTextFocus();
  const revision = model.getAlternativeVersionId();
  const text = model.getValue(undefined, true);
  busy.value = "正在校验、备份并保存…";
  error.value = backup.value = "";
  try {
    const doc = await bridgeApi.EditorSave(id, path, text, version);
    if (disposed) return;
    baseline = revision;
    version = doc.version;
    dirty.value = model.getAlternativeVersionId() !== baseline;
    backup.value = doc.backup;
    emit("saved", path, doc.backup);
  } catch (e) {
    if (!disposed) feedback.value.show("保存远程文件失败", String(e));
  } finally {
    busy.value = "";
    await nextTick();
    if (restoreFocus && !disposed) editor.focus();
  }
}
function request(action) {
  if (busy.value && ready.value) return;
  if (!dirty.value) return action();
  pending = action;
  confirm.value.showModal();
}
function close() {
  disposed = true;
  dialog.value.close();
  emit("close");
}
function discard() {
  confirm.value.close();
  pending();
}
function shortcut(event) {
  if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === "s") {
    event.preventDefault();
    event.stopPropagation();
    save();
  }
}
function beforeUnload(event) {
  if (dirty.value) {
    event.preventDefault();
    event.returnValue = true;
  }
}
onMounted(() => {
  dialog.value.showModal();
  window.addEventListener("beforeunload", beforeUnload);
  load();
});
onBeforeUnmount(() => {
  disposed = true;
  window.removeEventListener("beforeunload", beforeUnload);
  editor?.dispose();
  model?.dispose();
});
</script>

<template>
  <dialog
    ref="dialog"
    class="remote-editor"
    aria-label="远程文件编辑器"
    @cancel.prevent="request(close)"
    @keydown.capture="shortcut"
  >
    <div class="bar">
      <FileCode2 :size="18" />
      <bdi class="path" :title="path">{{ path }}</bdi>
      <span v-if="dirty" class="dirty">未保存</span>
      <button class="save" :disabled="!dirty || !!busy" @click="save">
        <Save :size="15" /> 保存 <kbd>Ctrl S</kbd>
      </button>
      <button
        aria-label="关闭编辑器"
        :disabled="!!busy && ready"
        @click="request(close)"
      >
        <X :size="18" />
      </button>
    </div>
    <div ref="host" class="code" :inert="!!busy"></div>
    <div class="bar status">
      <span v-if="error" role="alert">{{ error }}</span>
      <span v-else role="status">{{
        busy || (backup ? `已备份至 ${backup}` : "保存前自动备份")
      }}</span>
      <button v-if="error" :disabled="!!busy" @click="request(load)">
        重新读取
      </button>
      <template v-if="ready">
        <span>{{ language }}</span><span>UTF-8</span>
        <select
          aria-label="换行符"
          :value="eol"
          :disabled="!!busy"
          @change="model.pushEOL($event.target.value === 'LF' ? 0 : 1)"
        >
          <option>LF</option>
          <option>CRLF</option>
        </select>
      </template>
    </div>
    <dialog ref="confirm" aria-label="放弃未保存的修改" @cancel.stop>
      <strong>放弃未保存的修改？</strong>
      <p>继续后将丢失本次尚未保存的内容。</p>
      <div class="choices">
        <button autofocus @click="confirm.close()">继续编辑</button>
        <button class="discard" @click="discard">放弃修改</button>
      </div>
    </dialog>
  </dialog>
</template>

<style scoped>
.remote-editor {
  width: min(94vw, 1480px);
  height: 88vh;
  padding: 0;
  overflow: hidden;
}
.remote-editor[open] {
  display: grid;
  grid-template-rows: auto minmax(0, 1fr) auto;
}
.bar,
.choices {
  display: flex;
  align-items: center;
  gap: 12px;
}
.bar {
  padding: 9px 14px;
  border-bottom: 1px solid var(--line);
  min-width: 0;
}
.path,
.status > span:first-child {
  flex: 1;
  min-width: 0;
  user-select: text;
}
.path {
  font:
    14px Consolas,
    monospace;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.dirty {
  color: var(--warning);
  font-size: 12px;
}
.code {
  min-height: 0;
  min-width: 0;
  background: var(--canvas);
}
.status {
  border-top: 1px solid var(--line);
  border-bottom: none;
  font-size: 12px;
  color: var(--muted);
  padding-block: 6px;
}
.status > span:first-child {
  overflow-wrap: anywhere;
  max-height: 6em;
  overflow: auto;
}
button,
select {
  color: var(--text);
  background: var(--raised);
  min-height: 32px;
  border: 0;
  border-radius: 6px;
  padding: 0 10px;
}
button:enabled:hover,
select:hover {
  background: var(--hover);
}
button:focus-visible,
select:focus-visible {
  outline: 2px solid var(--blue);
  outline-offset: 2px;
}
.save:enabled {
  color: var(--on-accent);
  background: var(--green);
}
.save:enabled:hover {
  background: color-mix(in srgb, var(--green), var(--text) 20%);
}
select {
  width: auto;
}
kbd {
  font-size: 12px;
  color: inherit;
}
.choices {
  justify-content: flex-end;
}
.discard,
[role="alert"] {
  color: var(--danger);
}
</style>
