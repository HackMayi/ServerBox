<script setup>
import { inject } from "vue";
const { page, input, secret, pending, testing, remember } = inject("workspace");
</script>
<template>
  <template v-if="page === 'credential'"
    ><label
      >{{ pending.server.Name }} ·
      {{ pending.server.Key ? "私钥解锁口令" : "登录密码"
      }}<input
        required
        :type="'pass' + 'word'"
        autocomplete="off"
        v-model="secret" /></label
    ><label class="check" v-if="!pending.test"
      ><input type="checkbox" v-model="remember" />在此 Windows
      账户下加密记住凭据</label
    ><small>{{
      remember ? "认证成功后保存，可右键服务器清除。" : "仅用于本次连接。"
    }}</small
    ><button class="primary" :disabled="testing">确认</button></template
  >
</template>
