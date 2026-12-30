<script setup>
import { computed, inject, nextTick, ref, watch } from "vue";
import { api } from "../../bridge/client.ts";
import { Download, RefreshCw, PanelsTopLeft } from "lucide-vue-next";

const props = defineProps({ active: { type: Boolean, default: false } });
const { feedback, tabs, close } = inject("workspace") || {};
const status = ref(null);
const update = ref(null);
const downloaded = ref(null);
const busy = ref(false);
const confirmDownload = ref(null);
const confirmSSH = ref(null);
const disconnectSSH = ref(false);
const sshAction = ref("");
const phase = ref("");
const received = ref(0);
const total = ref(0);
let stopDownload;
const percent = computed(() => {
  if (total.value <= 0) return 0;
  return Math.min(100, Math.round((received.value / total.value) * 100));
});
const marquee = computed(
  () =>
    phase.value === "check" ||
    phase.value === "checksum" ||
    phase.value === "verify" ||
    total.value <= 0,
);
const progressLabel = computed(() => {
  if (phase.value === "check") return "正在检查更新…";
  if (phase.value === "checksum") return "正在下载校验文件…";
  if (phase.value === "verify") return "正在校验下载内容…";
  if (phase.value === "download")
    return total.value > 0 ? `正在下载 ${percent.value}%` : "正在下载更新包…";
  return "";
});
function listenDownload() {
  if (stopDownload !== undefined) return;
  stopDownload =
    globalThis.window?.runtime?.EventsOn?.("product:download", (event) => {
      if (!phase.value) return;
      phase.value = event?.phase || phase.value;
      received.value = Number(event?.received) || 0;
      total.value = Number(event?.total) || 0;
    }) ?? null;
}
function applyPending(pending) {
  if (!pending?.archive) return;
  downloaded.value = pending;
  update.value = {
    version: pending.version,
    available: true,
    asset: "",
    size: 0,
    manualInstall: pending.manualInstall,
  };
}
async function loadStatus() {
  status.value = await api.ProductSettings();
  applyPending(status.value?.pending);
}

async function run(title, action) {
  if (busy.value) return;
  const target = document.activeElement;
  busy.value = true;
  try {
    const message = await action();
    if (message) feedback.value.show(title, message, true, target);
  } catch (e) {
    feedback.value.show(`${title}失败`, String(e?.message || e), false, target);
  } finally {
    busy.value = false;
  }
}
watch(
  () => props.active,
  (active) => {
    if (active) {
      listenDownload();
      run("读取更新设置", loadStatus);
      return;
    }
    stopDownload?.();
    stopDownload = undefined;
  },
  { immediate: true },
);
function savePreference(event) {
  const enabled = event.target.checked;
  event.target.checked = status.value.preferences.autoCheckUpdates;
  run("保存更新设置", async () => {
    await api.SetProductSettings({ autoCheckUpdates: enabled });
    status.value.preferences.autoCheckUpdates = enabled;
    return "启动检查偏好已保存，下次启动生效。";
  });
}
function check() {
  run("检查更新", async () => {
    phase.value = "check";
    received.value = 0;
    total.value = 0;
    try {
      update.value = await api.CheckProductUpdate();
      await loadStatus();
      if (
        update.value.available &&
        status.value?.pending?.version === update.value.version
      )
        applyPending(status.value.pending);
      else downloaded.value = null;
      return update.value.available
        ? downloaded.value
          ? `版本 ${update.value.version} 已下载并校验，可直接安装。`
          : `发现版本 ${update.value.version}，下载需要确认。`
        : "当前已是最新稳定版本。";
    } finally {
      phase.value = "";
    }
  });
}
function download() {
  confirmDownload.value.close();
  run("下载更新", async () => {
    phase.value = "checksum";
    received.value = 0;
    total.value = 0;
    try {
      downloaded.value = await api.DownloadProductUpdate(true);
      return "下载和 SHA-256 校验完成。关闭应用后无需重新下载。";
    } finally {
      phase.value = "";
    }
  });
}
async function closeWorkspaceSSH() {
  const ids = (tabs?.value || []).map((tab) => tab.id);
  for (const id of ids) close?.(id);
  await api.CloseProductSSH();
  await nextTick();
  status.value = await api.ProductSettings();
}
async function continueAfterSSH(action) {
  status.value = await api.ProductSettings();
  if ((status.value?.activeSSH || 0) > 0) {
    sshAction.value = action;
    disconnectSSH.value = false;
    confirmSSH.value?.showModal();
    return;
  }
  if (action === "install")
    return run("安装更新", () => api.InstallProductUpdate(true));
  return openDirectory();
}
function confirmSSHAction() {
  if (!disconnectSSH.value) {
    feedback.value.show(
      "仍有活动 SSH 连接",
      "请勾选断开当前 SSH，或先手动关闭连接后再继续。已下载的更新包会保留。",
    );
    return;
  }
  const action = sshAction.value;
  confirmSSH.value?.close();
  run(action === "install" ? "安装更新" : "打开下载目录", async () => {
    await closeWorkspaceSSH();
    if ((status.value?.activeSSH || 0) > 0)
      throw new Error("仍有活动 SSH 连接，请手动关闭后重试");
    if (action === "install") {
      await api.InstallProductUpdate(true);
      return;
    }
    await api.OpenUpdateDownload();
    return downloaded.value?.installer
      ? "已请求打开下载目录。请退出所有 ServerBox 工作区后手动运行安装器，完成后重新启动。Cursor 中的 MCP 进程可以保持运行。"
      : "已请求打开下载目录。请将 ZIP 解压到新目录后运行。";
  });
}
function openDirectory() {
  run("打开下载目录", async () => {
    await api.OpenUpdateDownload();
    return downloaded.value?.installer
      ? "已请求打开下载目录。请退出所有 ServerBox 工作区后手动运行安装器，完成后重新启动。Cursor 中的 MCP 进程可以保持运行。"
      : "已请求打开下载目录。请将 ZIP 解压到新目录后运行。";
  });
}
function newWorkspace() {
  run("新建独立工作区", async () => {
    await api.NewWorkspaceWindow();
    return "已启动独立工作区。服务器配置为创建时的快照，之后不自动同步。";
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
      ZIP 内容。已校验的更新包会保留，关闭应用后无需重新下载。</small
    >
    <div class="actions">
      <button type="button" :disabled="busy" @click="check">
        <RefreshCw aria-hidden="true" />检查更新
      </button>
      <button
        v-if="update?.available && !downloaded"
        type="button"
        :disabled="busy"
        @click="confirmDownload.showModal()"
      >
        <Download aria-hidden="true" />下载 v{{ update.version }}
      </button>
    </div>
    <div v-if="progressLabel" class="progress-block" role="status">
      <small>{{ progressLabel }}</small>
      <div
        class="progress"
        :class="{ marquee }"
        role="progressbar"
        :aria-valuemin="0"
        :aria-valuemax="100"
        :aria-valuenow="marquee ? undefined : percent"
        :aria-label="progressLabel"
      >
        <i :style="marquee ? undefined : { width: `${percent}%` }"></i>
      </div>
    </div>
    <dialog
      ref="confirmDownload"
      aria-labelledby="download-title"
      aria-describedby="download-detail"
    >
      <strong id="download-title">确认下载 v{{ update?.version }}？</strong>
      <small id="download-detail"
        >约
        {{ Math.ceil((update?.size || 0) / 1048576) }}
        MB。下载完成后，可自行选择安装时间。</small
      >
      <div class="actions">
        <button type="button" :disabled="busy" @click="download">
          确认下载并校验</button
        ><button
          type="button"
          :disabled="busy"
          @click="confirmDownload.close()"
        >
          取消
        </button>
      </div>
    </dialog>
    <dialog
      ref="confirmSSH"
      aria-labelledby="ssh-title"
      aria-describedby="ssh-detail"
    >
      <strong id="ssh-title">仍有未断开的 SSH 连接</strong>
      <small id="ssh-detail"
        >当前工作区还有 {{ status?.activeSSH || 0 }} 个活动 SSH
        连接。可以勾选后直接断开并继续；如果手动关闭，已下载的更新包会保留，不必重新下载。</small
      >
      <label class="check"
        ><input v-model="disconnectSSH" type="checkbox" :disabled="busy" />断开当前工作区的
        SSH 连接并继续</label
      >
      <div class="actions">
        <button type="button" :disabled="busy" @click="confirmSSHAction">
          继续
        </button>
        <button type="button" :disabled="busy" @click="confirmSSH.close()">
          取消
        </button>
      </div>
    </dialog>
    <div v-if="downloaded" class="confirmation">
      <strong>v{{ update.version }} 已就绪</strong>
      <template v-if="!downloaded.manualInstall">
        <small
          >请保存工作、断开 SSH
          并退出其他工作区。确认后将退出程序，自动安装并重新打开主工作区。Cursor 中的 MCP 进程可以保持运行。便携版将转为安装版。</small
        >
        <button
          type="button"
          :disabled="busy"
          @click="continueAfterSSH('install')"
        >
          安装更新并重启
        </button>
      </template>
      <small v-else>{{
        downloaded.installer
          ? "请在主工作区执行自动更新，或退出所有窗口后手动运行安装器。"
          : "此版本仅提供便携 ZIP，请解压到新目录后运行。"
      }}</small>
      <button
        type="button"
        :disabled="busy"
        @click="continueAfterSSH('directory')"
      >
        打开下载目录，手动安装
      </button>
    </div>
    <div class="workspace">
      <strong>{{
        status?.independent
          ? `独立工作区 · ${status.workspace.slice(0, 8)}`
          : "主工作区"
      }}</strong>
      <small v-if="status?.dataDir"
        >配置目录：%APPDATA%\{{ status.dataDir
        }}{{ status.development ? "（开发版，与正式版分开）" : "" }}</small
      >
      <small
        >新窗口通过独立进程运行，并非原生同进程多窗口。会话不共享，配置为当前窗口的独立快照，不自动同步；加密凭据仅供同一
        Windows 用户使用。最多 8 个实例。</small
      >
      <button type="button" :disabled="busy || !status" @click="newWorkspace">
        <PanelsTopLeft aria-hidden="true" />新建独立工作区窗口
      </button>
    </div>
    <p v-if="busy && !progressLabel" role="status">正在处理，请稍候…</p>
  </section>
</template>

<style scoped>
.product-settings {
  display: grid;
  gap: 12px;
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
dialog {
  width: min(390px, 90vw);
  background: var(--surface);
  color: var(--text);
}
dialog small {
  margin-block: 12px 20px;
}
dialog .check {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  margin-bottom: 16px;
  line-height: 1.5;
}
dialog .actions {
  justify-content: flex-end;
}
.confirmation,
.workspace,
.progress-block {
  display: grid;
  gap: 10px;
  padding: 14px;
  background: var(--raised);
  border: var(--border);
  border-radius: 8px;
}
.progress {
  position: relative;
  height: 8px;
  overflow: hidden;
  border-radius: 999px;
  background: var(--canvas);
}
.progress i {
  display: block;
  height: 100%;
  width: 0;
  border-radius: inherit;
  background: var(--blue);
  transition: width 0.16s linear;
}
.progress.marquee i {
  width: 38%;
  animation: update-marquee 1.1s linear infinite;
}
@keyframes update-marquee {
  0% {
    transform: translateX(-120%);
  }
  100% {
    transform: translateX(280%);
  }
}
@media (prefers-reduced-motion: reduce) {
  .progress.marquee i {
    width: 100%;
    animation: none;
    opacity: 0.7;
  }
}
</style>
