<script setup>
import { computed, inject, onMounted, ref } from "vue";
import { api } from "../../bridge/client.ts";
import { groupServers } from "../servers/groupServers.js";

const { servers } = inject("workspace");
const policy = ref(null);
const busy = ref(false);
const message = ref("");
const grouped = computed(() => groupServers(servers.value || []));
const blocked = computed(() => new Set(policy.value?.disabled || []));
const grantedCount = computed(
  () =>
    (servers.value || []).filter((server) => !blocked.value.has(server.ID))
      .length,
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
    settings.disabled = [...(settings.disabled || [])];
    settings.grants = Object.assign(Object.create(null), settings.grants || {});
    policy.value = settings;
  });
}
onMounted(load);
function allowed(id) {
  return !blocked.value.has(id);
}
function toggleGrant(id, enabled) {
  const next = new Set(policy.value.disabled || []);
  if (enabled) next.delete(id);
  else next.add(id);
  policy.value.disabled = [...next];
}
function save() {
  return run(async () => {
    await api.SetMCPSettings({
      enabled: policy.value.enabled,
      restricted: false,
      disabled: policy.value.disabled || [],
      grants: {},
    });
    message.value = policy.value.enabled
      ? `已保存。当前 ${grantedCount.value} 台服务器默认拥有全部 MCP 权限。`
      : "已关闭 MCP，当前工作区的全部权限已停用。";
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
      <small v-if="policy">已开放 {{ grantedCount }} 台</small>
    </div>
    <div v-if="policy" class="mcp-form">
      <fieldset :disabled="busy">
        <label class="check"
          ><input v-model="policy.enabled" type="checkbox" />启用当前工作区的
          MCP</label
        >
        <small class="mcp-help"
          >默认开放当前工作区全部服务器，并授予现有 MCP
          工具的全部权限。取消勾选可排除单台服务器。写操作仍会弹出确认，未知主机指纹仍需先在桌面端核实。</small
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
            :class="{ granted: allowed(server.ID) }"
          >
            <label class="mcp-server-head">
              <input
                type="checkbox"
                :checked="allowed(server.ID)"
                @change="toggleGrant(server.ID, $event.target.checked)"
              />
              <span class="mcp-server-meta">
                <b>{{ server.Name }}</b>
                <small :title="`${server.User}@${server.Host}:${server.Port}`"
                  >{{ server.User }}@{{ server.Host }}:{{ server.Port }}</small
                >
              </span>
            </label>
          </div>
        </div>
        <small class="mcp-help"
          >保存后生效。关闭工作区 MCP 会停用所有服务器的权限。</small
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
.mcp-group {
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
.mcp-help,
.mcp-status,
.mcp-empty {
  display: block;
  margin: 0;
  line-height: 1.55;
  overflow-wrap: break-word;
}
button {
  min-height: 40px;
}
</style>
