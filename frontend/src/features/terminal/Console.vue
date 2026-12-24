<script setup>
import { sessionText } from "./sessionState.ts";
import { api as bridgeApi } from "../../bridge/client.ts";
import { onMounted, onBeforeUnmount, ref, watch, nextTick } from "vue";
import { Terminal } from "@xterm/xterm";
import { activeTheme, terminalPalette } from "../../shared/theme/theme.js";
import { FitAddon } from "@xterm/addon-fit";
import { SearchAddon } from "@xterm/addon-search";
import { X } from "lucide-vue-next";
const props = defineProps(["tab", "active", "size", "autoCopy"]);
import { reportDirectory } from "./workspace.js";
const emit = defineEmits(["unlock", "status", "notify", "zoom", "cwd"]);
const confirmPaste = ref(),
  buffer = ref("");
async function copy() {
  try {
    if (term.hasSelection())
      await window.runtime.ClipboardSetText(term.getSelection());
  } catch {
    emit("notify", "无法写入剪贴板");
  }
}
async function paste() {
  try {
    insert(await window.runtime.ClipboardGetText());
  } catch {
    emit("notify", "无法读取剪贴板");
  }
}
function pasted(e) {
  e.preventDefault();
  e.stopPropagation();
  insert(e.clipboardData.getData("text/plain"));
}
function finishPaste(ok) {
  const text = buffer.value;
  buffer.value = "";
  confirmPaste.value.close();
  if (ok && connected && props.active) term.paste(text);
  focus();
}
function wheel(e) {
  if (e.ctrlKey) {
    e.preventDefault();
    e.stopPropagation();
    emit("zoom", -Math.sign(e.deltaY));
  }
}
const api = bridgeApi;
const host = ref(),
  find = ref(false),
  query = ref(""),
  field = ref();
const fit = new FitAddon(),
  search = new SearchAddon();
const term = new Terminal({
  fontFamily: "Consolas, monospace",
  fontSize: props.size,
  cursorBlink: true,
  lineHeight: 1.21,
  scrollback: 6000,
  theme: terminalPalette[activeTheme.value],
});
watch(activeTheme, (mode) => {
  term.options.theme = terminalPalette[mode];
});
let dead = false,
  connected = false,
  chain = Promise.resolve();
const id = props.tab.id;
function status(s) {
  emit("status", s);
}
function focus() {
  if (props.active && !dead) {
    fit.fit();
    term.focus();
  }
}
function stop() {
  connected = false;
  api.Close(id);
}
function send(data) {
  if (!connected) return;
  chain = chain
    .then(() => api.Input(id, data))
    .catch((e) => {
      if (connected) {
        status(String(e));
        stop();
      }
    });
}
function insert(text) {
  if (!text || dead || !props.active || !connected) return;
  if (/[\r\n\x1b]/.test(text)) {
    buffer.value = text;
    confirmPaste.value.showModal();
    return;
  }
  term.paste(text);
  focus();
}
function showFind() {
  find.value = true;
  nextTick(() => field.value.focus());
}
async function connect(secret = "") {
  status(sessionText("connecting"));
  try {
    if (props.tab.container)
      await api.ContainerShell(
        props.tab.parent,
        id,
        props.tab.container,
        term.cols,
        term.rows,
      );
    else await api.Open(id, props.tab.server, secret, !!props.tab.remember);
    secret = "";
    if (dead) {
      stop();
      return;
    }
    connected = true;
    status(sessionText("connected"));
    focus();
    await api.Resize(id, term.cols, term.rows);
    while (connected) {
      const packet = await api.Read(id);
      if (!packet || dead) break;
      const data = Uint8Array.from(atob(packet), (c) => c.charCodeAt(0));
      await new Promise((done) => term.write(data, done));
    }
    if (!dead && connected) status(sessionText("disconnected"));
  } catch (e) {
    if (dead) return;
    if (/KEY_LOCKED|NEED_SECRET/.test(String(e))) {
      if (secret) emit("notify", "认证失败，请核对凭据");
      status(sessionText("locked"));
      emit("unlock");
      return;
    }
    status(String(e));
  } finally {
    stop();
  }
}
const observer = new ResizeObserver(() => {
  if (host.value?.clientWidth && host.value.clientHeight) fit.fit();
});
onMounted(() => {
  term.loadAddon(fit);
  term.loadAddon(search);
  term.open(host.value);
  term.parser.registerOscHandler(7, (value) => {
    const path = reportDirectory(value);
    if (path) emit("cwd", path);
    return true;
  });
  focus();
  observer.observe(host.value);
  term.onData(send);
  term.onResize(({ cols, rows }) => {
    if (connected) api.Resize(id, cols, rows).catch(() => {});
  });
  term.attachCustomKeyEventHandler((e) => {
    if (e.ctrlKey && e.shiftKey && e.code === "KeyF") {
      if (e.type === "keydown") showFind();
      return false;
    }
    if (e.ctrlKey && e.code === "KeyV") {
      e.preventDefault();
      if (e.type === "keydown" && !e.repeat) paste();
      return false;
    }
    if (e.ctrlKey && e.code === "KeyC" && (term.hasSelection() || e.shiftKey)) {
      e.preventDefault();
      if (e.type === "keydown") copy();
      return false;
    }
    return true;
  });
  const secret = props.tab.secret;
  delete props.tab.secret;
  connect(secret);
});
watch(
  () => props.active,
  () => nextTick(focus),
);
watch(
  () => props.size,
  (n) => {
    term.options.fontSize = n;
    nextTick(focus);
  },
);
onBeforeUnmount(() => {
  dead = true;
  observer.disconnect();
  stop();
  term.dispose();
});
defineExpose({ insert, connect, showFind, focus, stop });
</script>
<template>
  <div class="console">
    <div
      ref="host"
      class="screen"
      @contextmenu.capture.stop.prevent="paste"
      @paste.capture="pasted"
      @wheel.capture="wheel"
      @mouseup="autoCopy && $event.button === 0 && copy()"
    ></div>
    <dialog ref="confirmPaste" @cancel.prevent="finishPaste(false)">
      <h3>确认粘贴到 {{ tab.server.Name }}</h3>
      <p>内容包含换行或控制字符，粘贴后可能立即执行。</p>
      <pre
        >{{ buffer.slice(0, 2000)
        }}{{ buffer.length > 2000 ? "…（预览已截断）" : "" }}</pre>
      <div class="row">
        <button autofocus @click="finishPaste(false)">取消</button
        ><button class="primary" @click="finishPaste(true)">确认粘贴</button>
      </div>
    </dialog>
    <div v-if="find" class="finder row">
      <input
        ref="field"
        v-model="query"
        placeholder="搜索终端 · Enter 下一处"
        @keydown.enter="search.findNext(query)"
        @keydown.esc="
          find = false;
          focus();
        "
      /><button
        @click="
          find = false;
          focus();
        "
      >
        <X />
      </button>
    </div>
  </div>
</template>
