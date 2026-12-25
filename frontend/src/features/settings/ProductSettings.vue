<script setup>
import { inject, ref, watch } from "vue";
import { api } from "../../bridge/client.ts";
import { Download, RefreshCw, PanelsTopLeft } from "lucide-vue-next";

const props = defineProps({ active: { type: Boolean, default: false } });
const { feedback } = inject("workspace");
const status = ref(null);
const update = ref(null);
const downloaded = ref(null);
const busy = ref(false);
const confirmDownload = ref(null);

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
    if (active)
      run("读取更新设置", async () => {
        status.value = await api.ProductSettings();
      });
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
    update.value = await api.CheckProductUpdate();
    downloaded.value = null;
    return update.value.available
      ? `发现版本 ${update.value.version}，下载需要确认。`
      : "当前已是最新稳定版本。";
  });
}
function download() {
  confirmDownload.value.close();
  run("下载更新", async () => {
    downloaded.value = await api.DownloadProductUpdate(true);
    return "下载和 SHA-256 校验完成。";
  });
}
function openDirectory() {
  run("打开下载目录", async () => {
    await api.OpenUpdateDownload();
    return downloaded.value?.installer
      ? "已请求打开下载目录。请退出所有 ServerBox 工作区，手动运行安装器，完成后重新启动。"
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
        @click="confirmDownload.showModal()"
      >
        <Download aria-hidden="true" />下载 v{{ update.version }}
      </button>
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
    <div v-if="downloaded" class="confirmation">
      <strong>v{{ update.version }} 已就绪</strong>
      <template v-if="!downloaded.manualInstall">
        <small
          >请保存工作、断开 SSH
          并退出其他工作区。确认后将退出程序，自动安装并重新打开主工作区。便携版将转为安装版。</small
        >
        <button
          type="button"
          :disabled="busy"
          @click="run('安装更新', () => api.InstallProductUpdate(true))"
        >
          安装更新并重启
        </button>
      </template>
      <small v-else>{{
        downloaded.installer
          ? "请在主工作区执行自动更新，或退出所有窗口后手动运行安装器。"
          : "此版本仅提供便携 ZIP，请解压到新目录后运行。"
      }}</small>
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
    <p v-if="busy" role="status">正在处理，请稍候…</p>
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
dialog {
  width: min(390px, 90vw);
  background: var(--surface);
  color: var(--text);
}
dialog small {
  margin-block: 12px 20px;
}
dialog .actions {
  justify-content: flex-end;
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
