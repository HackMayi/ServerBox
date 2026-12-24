<script setup>
import { ref, watch } from "vue";
import { Download, RefreshCw, PanelsTopLeft } from "lucide-vue-next";

const props = defineProps({ active: { type: Boolean, default: false } });
const emit = defineEmits(["notify"]);
const status = ref(null);
const update = ref(null);
const downloaded = ref(null);
const busy = ref(false);
const message = ref("");
const error = ref("");
const confirmDownload = ref(false);

import { api } from "../../bridge/client.ts";
async function call(name, ...args) {
  return api[name](...args);
}
async function run(action) {
  if (busy.value) return;
  busy.value = true;
  error.value = "";
  try {
    await action();
  } catch (e) {
    error.value = String(e?.message || e);
    emit("notify", { message: error.value, error: true });
  } finally {
    busy.value = false;
  }
}
watch(
  () => props.active,
  (active) => {
    if (active)
      run(async () => {
        status.value = await call("ProductSettings");
      });
  },
  { immediate: true },
);
function savePreference(event) {
  const enabled = event.target.checked;
  run(async () => {
    await call("SetProductSettings", { autoCheckUpdates: enabled });
    status.value.preferences.autoCheckUpdates = enabled;
    message.value = "启动检查偏好已保存，下次启动生效。";
  });
}
function check() {
  run(async () => {
    update.value = await call("CheckProductUpdate");
    downloaded.value = null;
    confirmDownload.value = false;
    message.value = update.value.available
      ? `发现版本 ${update.value.version}，下载需要确认。`
      : "当前已是最新稳定版本。";
    emit("notify", { message: message.value, error: false });
  });
}
function download() {
  run(async () => {
    downloaded.value = await call("DownloadProductUpdate", true);
    confirmDownload.value = false;
    message.value = "下载和 SHA-256 校验完成。请打开目录后手动安装。";
    emit("notify", { message: message.value, error: false });
  });
}
function openDirectory() {
  run(async () => {
    await call("OpenUpdateDownload");
    message.value =
      "已请求打开下载目录。请退出所有 ServerBox 工作区，手动运行安装器，完成后重新启动。";
  });
}
function newWorkspace() {
  run(async () => {
    await call("NewWorkspaceWindow");
    message.value =
      "已启动独立进程工作区；服务器配置为创建时快照，之后不自动同步。";
    emit("notify", { message: message.value, error: false });
  });
}
</script>

<template>
  <section
    v-if="active"
    class="product-settings"
    aria-label="更新与工作区"
    :aria-busy="busy"
  >
    <div class="heading">
      <strong>更新与工作区</strong
      ><span v-if="status" class="badge">v{{ status.version }}</span>
    </div>
    <p>官方稳定版 · HackMayi / ServerBox</p>
    <label v-if="status" class="check"
      ><input
        type="checkbox"
        :checked="status.preferences.autoCheckUpdates"
        :disabled="busy"
        @change="savePreference"
      />启动时自动检查更新</label
    >
    <small
      >只检查版本，不会自动下载、安装或退出。下载通过 HTTPS，并验证 SHA-256 和
      ZIP 内容。</small
    >
    <div class="actions">
      <button type="button" :disabled="busy" @click="check">
        <RefreshCw aria-hidden="true" />检查更新
      </button>
      <button
        v-if="update?.available && !downloaded"
        type="button"
        :disabled="busy"
        @click="confirmDownload = true"
      >
        <Download aria-hidden="true" />下载 v{{ update.version }}
      </button>
    </div>
    <div v-if="confirmDownload" class="confirmation">
      <strong>确认下载更新？</strong>
      <small
        >约
        {{ Math.ceil((update?.size || 0) / 1048576) }}
        MB。校验后仅保存文件；这是手动安装流程，不会静默替换程序。</small
      >
      <div class="actions">
        <button type="button" :disabled="busy" @click="download">
          确认下载并校验</button
        ><button
          type="button"
          :disabled="busy"
          @click="confirmDownload = false"
        >
          取消
        </button>
      </div>
    </div>
    <div v-if="downloaded" class="confirmation">
      <strong>校验完成 · 等待手动安装</strong>
      <small>{{
        downloaded.installer
          ? "打开目录，退出全部工作区后运行 ServerBox-setup.exe，安装后重新启动。"
          : "此版本仅提供便携 ZIP，请解压到新目录手动运行，或从官方发布页获取安装器。"
      }}</small>
      <small
        >当前工作区有活动 SSH
        时会阻止打开更新目录。其他工作区的连接也须手动断开。</small
      >
      <button type="button" :disabled="busy" @click="openDirectory">
        打开下载目录，手动安装
      </button>
    </div>
    <div class="workspace">
      <strong>{{
        status?.independent
          ? `独立工作区 · ${status.workspace.slice(0, 8)}`
          : "主工作区"
      }}</strong>
      <small
        >新窗口通过独立进程运行，并非原生同进程多窗口。会话不共享，配置为当前窗口的独立快照，不自动同步；加密凭据仅供同一
        Windows 用户使用。最多 8 个实例。</small
      >
      <button type="button" :disabled="busy || !status" @click="newWorkspace">
        <PanelsTopLeft aria-hidden="true" />新建独立工作区窗口
      </button>
    </div>
    <p v-if="busy" role="status">正在处理，请稍候…</p>
    <p v-if="error" class="danger" role="alert">{{ error }}</p>
    <p v-else-if="message" role="status">{{ message }}</p>
  </section>
</template>

<style scoped>
.product-settings {
  display: grid;
  gap: 12px;
  padding-block: 16px;
  border-bottom: var(--border);
}
.heading,
.actions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}
.heading {
  justify-content: space-between;
}
.badge {
  color: var(--blue);
  font-variant-numeric: tabular-nums;
}
p {
  margin: 0;
}
small {
  display: block;
  line-height: 1.65;
  overflow-wrap: anywhere;
}
button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  min-height: 44px;
  padding: 10px 14px;
  background: var(--raised);
  border: var(--border);
}
button:hover:not(:disabled) {
  background: var(--hover);
}
button:focus-visible,
input:focus-visible {
  outline: 2px solid var(--blue);
  outline-offset: 3px;
}
button:disabled {
  opacity: 0.55;
  cursor: wait;
}
button svg {
  width: 16px;
  height: 16px;
}
.confirmation,
.workspace {
  display: grid;
  gap: 10px;
  padding: 14px;
  background: var(--raised);
  border: var(--border);
  border-radius: 8px;
}
</style>
