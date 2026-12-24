<script setup>
import ServerForm from "../servers/ServerForm.vue";
import CredentialForm from "../servers/CredentialForm.vue";
import SettingsPanel from "./SettingsPanel.vue";
import { inject } from "vue";
const {
  ref,
  X,
  Pencil,
  Trash2,
  localStorage,
  servers,
  filter,
  modal,
  page,
  form,
  input,
  pending,
  testing,
  command,
  commands,
  encrypted,
  keys,
  titles,
  hide,
  edit,
  submit,
  close,
} = inject("workspace");
</script>
<template>
  <dialog ref="modal" @cancel.prevent="!testing && hide()">
    <form @submit.prevent="submit($event.submitter?.value)">
      <h3>
        {{ titles[page]
        }}<button type="button" :disabled="testing" @click="hide"><X /></button>
      </h3>
      <ServerForm v-if="page === 'edit'" />
      <CredentialForm v-if="page === 'credential'" />
      <template v-if="page === 'keys'"
        ><small
          >点击服务器名称可以更换密钥。粘贴的私钥已加密，不显示正文。</small
        >
        <p v-if="!servers.some((s) => s.Key)">尚未关联密钥</p>
        <div v-for="s in servers.filter((s) => encrypted(s.Key))" :key="s.ID">
          已加密私钥
          <button type="button" @click="edit(s)">{{ s.Name }}</button>
        </div>
        <div v-for="k in keys" :key="k">
          <code>{{ k }}</code><button
            type="button"
            v-for="s in servers.filter((s) => s.Key === k)"
            :key="s.ID"
            @click="edit(s)"
          >
            {{ s.Name }} <Pencil />
          </button></div
      ></template>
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
        <button class="danger">确认</button></template
      >
    </form>
  </dialog>
</template>
