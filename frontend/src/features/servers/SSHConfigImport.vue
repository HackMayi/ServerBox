<script setup>
import { inject, watch } from "vue";
import { useSSHConfigImport } from "./useSSHConfigImport.js";
const workspace = inject("workspace");
const { preview, selected, busy, error, choose, confirm } =
  useSSHConfigImport(workspace);
watch(error, (message) => {
  if (message) workspace.feedback.value.show("SSH Config 导入失败", message);
});
</script>
<template>
  <section class="ssh-config-import" aria-label="SSH Config 导入">
    <button type="button" :disabled="busy" @click="choose">
      {{ busy ? "处理中…" : "从 SSH Config 导入…" }}
    </button>
    <div v-if="preview" class="config-preview">
      <b>{{ preview.Source }} · {{ preview.Hosts.length }} 个具体 Host</b>
      <p>
        仅解析 HostName、User、Port、IdentityFile、ProxyJump。不会执行
        ProxyCommand、Include、Match；含不支持项的主机不可导入。确认时自动包含关联跳板。
      </p>
      <div class="config-hosts">
        <label
          v-for="host in preview.Hosts"
          :key="host.Alias"
          class="config-host"
        >
          <input
            v-model="selected"
            type="checkbox"
            :value="host.Alias"
            :disabled="busy || !!host.Issues.length"
          />
          <span
            ><b>{{ host.Alias }}</b> · {{ host.Server.User }}@{{
              host.Server.Host
            }}:{{ host.Server.Port
            }}<small>{{
              host.Server.AuthMode === "agent" ? "SSH Agent" : host.Server.Key
            }}</small
            ><small
              v-for="issue in host.Issues"
              :key="issue"
              class="config-issue"
              >{{ issue }}</small
            ></span
          >
        </label>
      </div>
      <p v-if="!preview.Hosts.length">
        没有具体 Host；通配规则仅用于匹配默认值，不创建主机。
      </p>
      <div class="row">
        <button type="button" :disabled="busy" @click="preview = null">
          取消</button
        ><button
          class="primary"
          type="button"
          :disabled="busy || !selected.length"
          @click="confirm"
        >
          确认导入 {{ selected.length }} 台及关联跳板
        </button>
      </div>
    </div>
  </section>
</template>
<style scoped>
.ssh-config-import {
  margin-block: 8px 16px;
}
.config-preview {
  margin-top: 12px;
  padding: 16px;
  border: 1px solid var(--border, #64748b);
  border-radius: 8px;
}
.config-preview p {
  font-size: 13px;
  line-height: 1.6;
}
.config-hosts {
  max-height: 260px;
  overflow-y: auto;
  margin-block: 12px;
}
.config-host {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  padding: 10px 0;
}
.config-host input {
  width: auto;
  margin-top: 4px;
}
.config-host span {
  min-width: 0;
  overflow-wrap: anywhere;
}
.config-host small {
  display: block;
}
.config-issue {
  color: var(--danger, #dc625f);
}
</style>
