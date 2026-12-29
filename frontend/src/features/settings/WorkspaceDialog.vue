<script setup>
import ServerForm from "../servers/ServerForm.vue";
import CredentialForm from "../servers/CredentialForm.vue";
import SettingsPanel from "./SettingsPanel.vue";
import KeyManager from "./KeyManager.vue";
import { inject } from "vue";
const {
  ref,
  X,
  Trash2,
  localStorage,
  modal,
  page,
  form,
  input,
  pending,
  skipCloseConfirmation,
  testing,
  command,
  commands,
  titles,
  hide,
  submit,
  close,
} = inject("workspace");
</script>
<template>
  <dialog
    ref="modal"
    :class="{
      'server-dialog': page === 'edit',
      'settings-dialog': page === 'settings',
    }"
    :aria-label="titles[page]"
    @cancel.prevent="!testing && hide()"
  >
    <form @submit.prevent="submit($event.submitter?.value)">
      <h3>
        {{ titles[page]
        }}<button
          type="button"
          aria-label="关闭"
          :disabled="testing"
          @click="hide"
        >
          <X />
        </button>
      </h3>
      <ServerForm v-if="page === 'edit'" />
      <CredentialForm v-if="page === 'credential'" />
      <KeyManager v-if="page === 'keys'" />
      <SettingsPanel v-if="page === 'settings'" />
      <template v-if="page === 'commands'"
        ><div v-for="(c, i) in commands" :key="i" class="row">
          <code>{{ c }}</code><button
            type="button"
            @click="
              commands.splice(i, 1);
              localStorage.commands = JSON.stringify(commands);
            "
          >
            <Trash2 />
          </button>
        </div>
        <div class="row">
          <input v-model="command" placeholder="输入单行命令" /><button
            class="primary"
          >
            添加
          </button>
        </div></template
      >
      <template v-if="page === 'renameGroup'">
        <p>
          修改「{{
            pending.group
          }}」的名称。若新名称已存在，该组服务器会合并过去。
        </p>
        <label
          >分组名称<input
            v-model="form.Group"
            maxlength="64"
            placeholder="输入新的分组名称"
        /></label>
        <button class="primary">保存</button>
      </template>
      <template v-if="page === 'remove' || page === 'close'"
        ><p>
          {{
            page === "remove"
              ? `删除 ${form.Name} 的连接配置？本机密钥文件会保留。`
              : pending.container
                ? `关闭 ${pending.label} 的容器终端？主机连接将保留。`
                : `关闭 ${pending.server.Name} 的 SSH 连接？关联的容器终端和隧道也会断开。`
          }}
        </p>
        <label v-if="page === 'close'" class="check"
          ><input
            type="checkbox"
            v-model="skipCloseConfirmation"
          />下次直接关闭，不再确认</label
        >
        <button class="danger">确认</button></template
      >
    </form>
  </dialog>
</template>
<style scoped>
.settings-dialog {
  width: min(860px, calc(100vw - 24px));
  height: min(680px, calc(92vh - 24px));
  padding: 0;
  overflow: hidden;
}
.settings-dialog form {
  height: 100%;
  min-height: 0;
  gap: 0;
}
.settings-dialog h3 {
  flex: none;
  justify-content: space-between;
  padding: 13px 20px;
  border-bottom: var(--border);
  font-size: 17px;
}
.settings-dialog h3 button {
  padding: 8px;
  color: var(--muted);
}
.settings-dialog h3 button:hover {
  background: var(--hover);
  color: var(--text);
}
.server-dialog {
  width: min(580px, calc(100vw - 24px));
  padding: 0;
  overflow: hidden;
  background: var(--surface);
}
.server-dialog form {
  max-height: calc(92vh - 2px);
  gap: 0;
  color: var(--text);
}
.server-dialog h3 {
  flex: none;
  justify-content: space-between;
  padding: 13px 20px;
  border-bottom: var(--border);
  font-size: 17px;
}
.server-dialog h3 button {
  padding: 8px;
  color: var(--muted);
}
.server-dialog h3 button:hover {
  background: var(--hover);
  color: var(--text);
}
</style>
