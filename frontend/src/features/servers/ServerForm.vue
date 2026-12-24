<script setup>
import { inject } from "vue";
import SSHConfigImport from "./SSHConfigImport.vue";
const {
  Trash2,
  FolderOpen,
  api,
  servers,
  page,
  form,
  auth,
  input,
  testing,
  pasted,
  source,
  protectedKey,
  pasteKey,
  keys,
  groups,
  show,
  loginSecret,
  keepLogin,
  edit,
  parse,
  save,
  select,
} = inject("workspace");
</script>
<template>
  <template v-if="page === 'edit'">
    <div class="server-fields">
      <div class="quick-fill">
        <label for="ssh-command">SSH 命令</label>
        <SSHConfigImport />
        <div class="row">
          <input
            id="ssh-command"
            v-model="input"
            spellcheck="false"
            placeholder="例如 ssh -p 22 user@host"
            @keydown.enter.prevent="parse"
          />
          <button type="button" @click="parse">解析</button>
        </div>
      </div>
      <div class="pair">
        <label
          >服务器名称<input
            required
            v-model.trim="form.Name"
            placeholder="例如 生产服务器" /></label
        ><label
          >分组<input list="groups" v-model="form.Group" /><datalist
            id="groups"
          >
            <option
              v-for="g in new Set([
                '生产环境',
                '测试环境',
                '海外节点',
                ...servers.map((s) => s.Group),
              ])"
              :key="g"
            >
              {{ g }}
            </option>
          </datalist></label
        >
      </div>
      <div class="pair">
        <label
          >地址或域名<input
            required
            v-model.trim="form.Host"
            placeholder="IP 地址或域名"
            spellcheck="false" /></label
        ><label
          >端口<input
            type="number"
            required
            min="1"
            max="65535"
            v-model.number="form.Port"
        /></label>
      </div>
      <div class="pair">
        <label>用户名<input required v-model.trim="form.User" /></label
        ><label
          >认证方式<select v-model="auth">
            <option value="key">SSH 私钥</option>
            <option value="credential">密码登录</option>
            <option value="agent">本机 SSH Agent</option>
          </select></label
        >
      </div>
      <div v-if="auth === 'key'" class="key-source">
        <div class="source-switch" role="group" aria-label="私钥来源">
          <button
            type="button"
            :aria-pressed="source === 'path'"
            @click="source = 'path'"
          >
            私钥路径</button
          ><button
            type="button"
            :aria-pressed="source === 'paste'"
            @click="source = 'paste'"
          >
            粘贴私钥
          </button>
        </div>
        <template v-if="source === 'paste'">
          <textarea
            class="key-input"
            aria-label="私钥内容"
            v-model="pasted"
            :required="!protectedKey"
            :disabled="testing"
            autocomplete="off"
            spellcheck="false"
            autocorrect="off"
            autocapitalize="off"
            :placeholder="
              protectedKey
                ? '已加密，留空沿用，粘贴新私钥可替换'
                : '粘贴完整的 OpenSSH 或 PEM 私钥，包含 BEGIN 和 END 行'
            "
          ></textarea>
          <small
            >使用 Windows
            当前账户加密保存，备份不包含私钥。更换地址、端口或用户名后请重新粘贴。</small
          ></template
        >
        <label v-else>
          <div class="row">
            <input
              list="keys"
              aria-label="私钥路径"
              @paste="pasteKey"
              required
              v-model="form.Key"
              placeholder="选择本机文件或已用密钥"
            /><datalist id="keys">
              <option v-for="k in keys" :key="k">{{ k }}</option></datalist
            ><button
              type="button"
              @click="
                async () => {
                  form.Key = (await api.PickKey()) || form.Key;
                }
              "
            >
              <FolderOpen />选择
            </button>
          </div></label
        >
      </div>
      <small v-else-if="auth === 'agent'"
        >使用本机 SSH Agent 已载入的密钥；Windows 默认连接 OpenSSH Agent named
        pipe，不转发 Agent。</small
      >
      <div v-else class="key-source">
        <label
          >登录密码<input
            data-login
            :type="'pass' + 'word'"
            v-model="loginSecret"
            autocomplete="off"
            :disabled="testing"
            placeholder="留空使用已保存密码，或在连接时输入"
        /></label>
        <label class="check"
          ><input
            type="checkbox"
            v-model="keepLogin"
            :disabled="testing || !loginSecret"
          />在此 Windows 账户下加密记住密码</label
        >
        <small>{{
          !loginSecret
            ? "可右键服务器清除已保存的凭据。"
            : keepLogin
              ? "保存时加密存储。选择「保存并连接」时，认证成功后才记住密码。"
              : "仅用于测试或本次连接。单独保存不会更新密码。"
        }}</small>
      </div>
      <div class="connection-options">
        <label
          >跳板主机<select v-model="form.JumpID">
            <option value="">直接连接</option>
            <option
              v-for="s in servers.filter((s) => s.ID !== form.ID)"
              :key="s.ID"
              :value="s.ID"
            >
              {{ s.Name }} · {{ s.User }}@{{ s.Host }}
            </option>
          </select></label
        >
        <label class="check"
          ><input type="checkbox" v-model="form.Favorite" />组内置顶</label
        >
      </div>
      <small v-if="form.JumpID"
        >每跳独立核对指纹。跳板密码或私钥口令需先在该主机连接成功时加密记住，缺失时请先连接跳板。</small
      >
    </div>
    <div class="row actions">
      <button
        type="button"
        v-if="servers.some((s) => s.ID === form.ID)"
        class="danger"
        aria-label="删除服务器配置"
        title="删除服务器配置"
        @click="show('remove')"
      >
        <Trash2 /></button
      ><button value="test" :disabled="testing">
        {{ testing ? "测试中…" : "测试连接" }}</button
      ><button value="save" :disabled="testing">保存</button
      ><button class="primary" value="connect" :disabled="testing">
        保存并连接
      </button>
    </div>
  </template>
</template>
<style scoped>
.server-fields {
  display: flex;
  flex-direction: column;
  gap: 14px;
  padding: 16px 22px 20px;
  overflow: auto;
  scrollbar-width: thin;
  scrollbar-color: var(--line) transparent;
  font-size: 13px;
  container-type: inline-size;
}
.server-fields > * {
  flex: none;
}
.server-fields label {
  gap: 6px;
  color: var(--text);
}
.server-fields small {
  color: var(--muted);
  font-size: 12px;
  line-height: 1.6;
}
.server-fields :is(input:not([type="checkbox"]), select, button),
.actions button {
  min-height: 36px;
  padding: 7px 11px;
  border-radius: 7px;
}
.server-fields :is(input, textarea)::placeholder {
  color: var(--muted);
  opacity: 1;
}
.server-fields :is(input:not([type="checkbox"]), select, textarea):focus {
  border-color: var(--blue);
  outline: none;
  box-shadow: 0 0 0 3px color-mix(in srgb, var(--blue) 15%, transparent);
}
.quick-fill {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 6px;
  padding: 10px 14px 14px;
  background: var(--canvas);
  border: var(--border);
  border-radius: 10px;
}
.quick-fill > label {
  grid-area: 1 / 1;
  justify-self: start;
  align-self: start;
  line-height: 30px;
  z-index: 1;
}
.quick-fill .ssh-config-import {
  grid-area: 1 / 1;
  margin: 0;
  padding: 0;
  border: none;
  min-width: 0;
}
.quick-fill :deep(.ssh-config-import > button) {
  margin-left: auto;
  background: transparent;
  padding: 4px 6px;
  min-height: 30px;
  color: var(--blue);
}
.quick-fill :deep(.ssh-config-import > button:hover) {
  background: var(--selected);
}
.quick-fill :deep(.config-preview) {
  background: var(--surface);
  border: var(--border);
  overflow-wrap: anywhere;
  padding: 12px;
}
.quick-fill :deep(.config-preview .row) {
  flex-wrap: wrap;
}
.quick-fill :deep(.config-preview button) {
  white-space: normal;
}
.quick-fill :deep(.config-host input) {
  width: 16px;
  flex-shrink: 0;
}
.source-switch {
  display: flex;
  width: fit-content;
  background: var(--raised);
  border-radius: 8px;
  gap: 3px;
  padding: 3px;
}
.source-switch button[aria-pressed] {
  min-height: 29px;
  padding: 4px 13px;
  color: var(--muted);
  background: transparent;
}
.source-switch button[aria-pressed="false"]:hover {
  color: var(--text);
  background: var(--hover);
}
.source-switch button[aria-pressed="true"] {
  color: var(--blue);
  background: var(--surface);
  box-shadow: 0 1px 3px #10244122;
  font-weight: 600;
}
.connection-options {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: end;
  gap: 20px;
  border-top: var(--border);
  padding-top: 14px;
}
.server-fields .check {
  min-height: 36px;
  cursor: pointer;
  gap: 8px;
}
.check input {
  width: 16px;
  height: 16px;
  margin: 0;
}
.actions {
  flex: none;
  flex-wrap: wrap;
  gap: 8px;
  padding: 14px 22px;
  border-top: var(--border);
  background: var(--canvas);
}
.actions button {
  padding-inline: 15px;
  font-size: 13px;
}
.actions .danger {
  padding-inline: 10px;
}
.actions button:disabled {
  opacity: 0.6;
  cursor: not-allowed;
}
@container (max-width: 390px) {
  .pair {
    grid-template-columns: minmax(0, 1fr);
  }
  .quick-fill > label,
  .quick-fill .ssh-config-import {
    grid-area: auto;
  }
  .quick-fill :deep(.ssh-config-import > button) {
    margin-left: 0;
    padding-left: 0;
  }
}
@media (max-width: 440px) {
  .server-fields,
  .actions {
    padding-inline: 12px;
  }
  .actions button {
    padding-inline: 8px;
  }
}
</style>
