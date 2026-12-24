<script setup>
import { inject } from "vue";
import ProductSettings from "./ProductSettings.vue";
const {
  Appearance,
  localStorage,
  page,
  input,
  feedback,
  size,
  source,
  closeToTray,
  savingClose,
  changeClose,
  recent,
  autoRetry,
  autoCopy,
  confirmSessionClose,
  show,
} = inject("workspace");
</script>
<template>
  <template v-if="page === 'settings'">
    <Appearance />
    <ProductSettings :active="true" />
    <div class="key-source">
      <label class="check"
        ><input
          type="checkbox"
          :checked="closeToTray"
          :disabled="savingClose"
          @change="changeClose"
        />点击 × 时隐藏到系统托盘</label
      ><small>{{
        closeToTray
          ? "SSH 会话将保持连接。单击托盘图标恢复窗口，右键可退出。"
          : "点击 × 退出程序。有活动连接时会先询问确认。"
      }}</small>
    </div>
    <label
      >终端字号 · {{ size }} px<input
        type="range"
        min="12"
        max="26"
        v-model.number="size"
        @input="
          (e) => {
            localStorage.size = e.target.value;
          }
        " /></label
    ><label class="check"
      ><input
        type="checkbox"
        v-model="autoRetry"
      />网络中断自动重连（最多三次）</label
    ><label class="check"
      ><input type="checkbox" v-model="autoCopy" />选中终端文字后自动复制</label
    ><label class="check"
      ><input
        type="checkbox"
        v-model="confirmSessionClose"
      />关闭会话前确认</label
    ><button
      type="button"
      @click="
        recent = [];
        feedback.show(
          '最近连接记录已清空',
          '已保存的服务器配置不受影响。',
          true,
        );
      "
    >
      清空最近连接</button
    ><small>右键粘贴 · Ctrl + 滚轮调整字号</small
    ><small>快捷键 Ctrl K 搜索服务器 Ctrl Shift N 新建服务器</small></template
  >
</template>
