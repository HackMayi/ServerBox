<script setup>
import { computed, inject, onMounted, ref } from "vue";
import { api } from "../../bridge/client.ts";
import { groupServers } from "../servers/groupServers.js";

const { servers } = inject("workspace");
const policy = ref(null);
const busy = ref(false);
const message = ref("");
const grouped = computed(() => groupServers(servers.value || []));
const grantedCount = computed(
  () =>
    Object.keys(policy.value?.grants || {}).filter((id) =>
      (servers.value || []).some((server) => server.ID === id),
    ).length,
);

async function run(action) {
  if (busy.value) return;
  busy.value = true;
  message.value = "";
  try {
    await action();
  } catch (error) {
    message.value = String(error?.message || error);
  } finally {
    busy.value = false;
  }
}
function load() {
  return run(async () => {
    const settings = await api.MCPSettings();
    settings.grants = Object.assign(Object.create(null), settings.grants);
    policy.value = settings;
  });
}
onMounted(load);
function grantOf(id) {
  return policy.value?.grants[id];
}
function toggleGrant(id, enabled) {
  if (enabled)
    policy.value.grants[id] = {
      service: "",
      container: "",
      directory: "",
      file: "",
      runbook: "",
      write: false,
    };
  else delete policy.value.grants[id];
}
function save() {
  return run(async () => {
    await api.SetMCPSettings(policy.value);
    message.value = policy.value.enabled
      ? `工作区授权已保存，当前授权 ${grantedCount.value} 台服务器。`
      : "已关闭 MCP，当前工作区的全部授权已停用。";
  });
}
function copyConfig() {
  return run(async () => {
    await window.runtime.ClipboardSetText(await api.MCPCursorConfig());
    message.value = "已复制当前工作区的 Cursor mcpServers 配置。";
  });
}
</script>
<template>
  <section class="mcp-settings" aria-labelledby="mcp-title" :aria-busy="busy">
    <div class="mcp-heading">
      <strong id="mcp-title">MCP 授权</strong>
      <small v-if="policy">已授权 {{ grantedCount }} 台</small>
    </div>
    <div v-if="policy" class="mcp-form">
      <fieldset :disabled="busy">
        <label class="check"
          ><input v-model="policy.enabled" type="checkbox" />启用当前工作区的
          MCP 授权</label
        >
        <small class="mcp-help"
          >勾选服务器后保存即可授权。不必先在桌面端连接；未授权的服务器不会出现在
          AI 可用列表中。</small
        >
        <p v-if="!grouped.length" class="mcp-empty">当前工作区还没有服务器。</p>
        <div
          v-for="[group, items] in grouped"
          :key="group"
          class="mcp-group"
        >
          <strong class="mcp-group-name">{{ group }}</strong>
          <div
            v-for="server in items"
            :key="server.ID"
            class="mcp-server"
            :class="{ granted: !!grantOf(server.ID) }"
          >
            <label class="mcp-server-head">
              <input
                type="checkbox"
                :checked="!!grantOf(server.ID)"
                @change="toggleGrant(server.ID, $event.target.checked)"
              />
              <span class="mcp-server-meta">
                <b>{{ server.Name }}</b>
                <small :title="`${server.User}@${server.Host}:${server.Port}`"
                  >{{ server.User }}@{{ server.Host }}:{{ server.Port }}</small
                >
              </span>
            </label>
            <div v-if="grantOf(server.ID)" class="mcp-grant">
              <label
                >服务名<input
                  v-model.trim="grantOf(server.ID).service"
                  placeholder="nginx.service"
              /></label>
              <label
                >容器名<input
                  v-model.trim="grantOf(server.ID).container"
                  placeholder="可选"
              /></label>
              <label
                >授权目录<input
                  v-model.trim="grantOf(server.ID).directory"
                  placeholder="/srv/app"
              /></label>
              <label
                >授权文件<input
                  v-model.trim="grantOf(server.ID).file"
                  placeholder="/srv/app/data/settings.json"
                  :aria-describedby="`mcp-file-help-${server.ID}`"
              /></label>
              <label
                >运行手册<select v-model="grantOf(server.ID).runbook">
                  <option value="">无</option>
                  <option value="reload-nginx">reload-nginx</option>
                </select></label
              >
              <label class="mcp-write"
                ><input
                  v-model="grantOf(server.ID).write"
                  type="checkbox"
                />允许写操作</label
              >
              <small :id="`mcp-file-help-${server.ID}`" class="mcp-help wide"
                >可读 .txt、.md、.csv、.json。写操作仅更新
                /srv/应用/data/ 下的业务 JSON。</small
              >
            </div>
          </div>
        </div>
        <small class="mcp-help"
          >保存后生效。关闭工作区授权会停用所有服务器的权限。</small
        >
        <button type="button" @click="save">保存授权</button>
      </fieldset>
    </div>
    <button v-else-if="!busy" type="button" @click="load">重新读取授权</button>
    <button type="button" :disabled="busy" @click="copyConfig">
      复制 Cursor MCP 配置
    </button>
    <small class="mcp-status" role="status">{{ message }}</small>
  </section>
</template>
<style scoped>
.mcp-settings,
.mcp-form,
fieldset,
.mcp-group,
.mcp-grant,
.mcp-grant label:not(.mcp-write) {
  display: grid;
  gap: 8px;
  min-width: 0;
  width: 100%;
}
.mcp-settings {
  gap: 12px;
}
.mcp-heading {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 12px;
}
.mcp-heading small,
.mcp-help,
.mcp-status,
.mcp-empty,
.mcp-group-name,
.mcp-server-meta small {
  color: var(--muted);
}
fieldset {
  margin: 0;
  padding: 0;
  border: 0;
  gap: 12px;
}
.mcp-group {
  gap: 8px;
}
.mcp-group-name {
  font-size: 12px;
  font-weight: 650;
  letter-spacing: 0.02em;
}
.mcp-server {
  display: grid;
  gap: 10px;
  width: 100%;
  min-width: 0;
  padding: 10px 12px;
  background: var(--raised);
  border: var(--border);
  border-radius: 8px;
}
.mcp-server.granted {
  border-color: var(--blue);
}
.mcp-server-head {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  width: 100%;
  min-width: 0;
  cursor: pointer;
}
.mcp-server-head input {
  flex: none;
  width: auto;
  margin-top: 3px;
}
.mcp-server-meta {
  display: grid;
  gap: 2px;
  min-width: 0;
  flex: 1;
}
.mcp-server-meta b,
.mcp-server-meta small {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.mcp-server-meta small {
  margin-left: 0;
  font-size: 12px;
}
.mcp-grant {
  grid-template-columns: repeat(2, minmax(0, 1fr));
  padding-top: 2px;
}
.mcp-write {
  display: flex;
  align-items: center;
  gap: 8px;
  align-self: end;
  min-height: 40px;
}
.mcp-write input {
  width: auto;
}
.wide {
  grid-column: 1 / -1;
}
.mcp-help,
.mcp-status,
.mcp-empty {
  display: block;
  margin: 0;
  line-height: 1.55;
  overflow-wrap: break-word;
}
button,
select,
input:not([type="checkbox"]) {
  min-height: 40px;
}
@media (max-width: 640px) {
  .mcp-grant {
    grid-template-columns: 1fr;
  }
}
</style>
