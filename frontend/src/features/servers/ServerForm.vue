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
  <template v-if="page === 'edit'"
    ><SSHConfigImport />
    <div class="row">
      <input
        v-model="input"
        placeholder="粘贴 ssh -i 路径 用户名@地址"
      /><button type="button" @click="parse">解析</button>
    </div>
    <div class="pair">
      <label>服务器名称<input required v-model.trim="form.Name" /></label
      ><label
        >分组<input list="groups" v-model="form.Group" /><datalist id="groups">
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
      <label>地址或域名<input required v-model.trim="form.Host" /></label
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
      <div class="row">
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
    <small
      >每跳独立核对指纹。跳板密码或私钥口令需先在该主机连接成功时加密记住，缺失时请先连接跳板。</small
    >
    <label class="check"
      ><input type="checkbox" v-model="form.Favorite" />组内置顶</label
    >
    <div class="row actions">
      <button
        type="button"
        v-if="servers.some((s) => s.ID === form.ID)"
        class="danger"
        @click="show('remove')"
      >
        <Trash2 /></button
      ><button value="test" :disabled="testing">
        {{ testing ? "测试中…" : "测试连接" }}</button
      ><button value="save" :disabled="testing">保存</button
      ><button class="primary" value="connect" :disabled="testing">
        保存并连接
      </button>
    </div></template
  >
</template>
