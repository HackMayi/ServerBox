<script setup>
import { inject, ref } from "vue";
import {
  AppWindow,
  Bot,
  Palette,
  RefreshCw,
  SquareTerminal,
} from "lucide-vue-next";
import MCPSettings from "./MCPSettings.vue";
import ProductSettings from "./ProductSettings.vue";
const {
  Appearance,
  localStorage,
  page,
  feedback,
  size,
  closeToTray,
  savingClose,
  changeClose,
  recent,
  autoRetry,
  autoCopy,
  confirmSessionClose,
} = inject("workspace");
const sections = [
  ["appearance", Palette, "外观"],
  ["terminal", SquareTerminal, "终端"],
  ["window", AppWindow, "窗口"],
  ["updates", RefreshCw, "更新与工作区"],
  ["mcp", Bot, "MCP 授权"],
];
const section = ref("appearance");
function clearRecent() {
  recent.value = [];
  feedback.value.show(
    "最近连接记录已清空",
    "已保存的服务器配置不受影响。",
    true,
  );
}
</script>
<template>
  <div v-if="page === 'settings'" class="settings-shell">
    <nav class="settings-nav" aria-label="设置分类">
      <button
        v-for="[id, icon, label] in sections"
        :key="id"
        type="button"
        :aria-current="section === id ? 'page' : undefined"
        :class="{ active: section === id }"
        @click="section = id"
      >
        <component :is="icon" aria-hidden="true" />{{ label }}
      </button>
    </nav>
    <div class="settings-pane">
      <div v-show="section === 'appearance'" class="settings-section">
        <Appearance />
      </div>
      <div v-show="section === 'terminal'" class="settings-section">
        <strong>终端</strong>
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
        >
        <label class="check"
          ><input
            type="checkbox"
            v-model="autoRetry"
          />网络中断自动重连（最多三次）</label
        >
        <label class="check"
          ><input
            type="checkbox"
            v-model="autoCopy"
          />选中终端文字后自动复制</label
        >
        <label class="check"
          ><input
            type="checkbox"
            v-model="confirmSessionClose"
          />关闭会话前确认</label
        >
        <button type="button" @click="clearRecent">清空最近连接</button>
        <small>右键粘贴 · Ctrl + 滚轮调整字号</small>
        <small>快捷键 Ctrl K 搜索服务器 Ctrl Shift N 新建服务器</small>
      </div>
      <div v-show="section === 'window'" class="settings-section">
        <strong>窗口</strong>
        <label class="check"
          ><input
            type="checkbox"
            :checked="closeToTray"
            :disabled="savingClose"
            @change="changeClose"
          />点击 × 时隐藏到系统托盘</label
        >
        <small>{{
          closeToTray
            ? "SSH 会话将保持连接。单击托盘图标恢复窗口，右键可退出。"
            : "点击 × 退出程序。有活动连接时会先询问确认。"
        }}</small>
      </div>
      <div v-show="section === 'updates'" class="settings-section">
        <ProductSettings :active="section === 'updates'" />
      </div>
      <div v-show="section === 'mcp'" class="settings-section">
        <MCPSettings />
      </div>
    </div>
  </div>
</template>
<style scoped>
.settings-shell {
  display: grid;
  grid-template-columns: 168px minmax(0, 1fr);
  flex: 1;
  min-height: 0;
}
.settings-nav {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 12px;
  border-right: var(--border);
  background: var(--canvas);
  overflow: auto;
}
.settings-nav button {
  justify-content: flex-start;
  width: 100%;
  min-height: 40px;
  padding: 8px 10px;
  color: var(--muted);
  background: transparent;
}
.settings-nav button:hover {
  background: var(--hover);
  color: var(--text);
}
.settings-nav button.active {
  background: var(--selected);
  color: var(--blue);
}
.settings-nav svg {
  width: 16px;
  height: 16px;
  flex: none;
}
.settings-pane {
  min-width: 0;
  min-height: 0;
  overflow: auto;
  padding: 18px 20px 22px;
}
.settings-section {
  display: grid;
  gap: 14px;
  min-width: 0;
}
.settings-section > strong {
  font-size: 15px;
}
.settings-section small {
  display: block;
  line-height: 1.55;
  color: var(--muted);
}
.settings-section button {
  justify-self: start;
  min-height: 40px;
  padding: 8px 14px;
  background: var(--raised);
  border: var(--border);
}
@media (max-width: 720px) {
  .settings-shell {
    grid-template-columns: 1fr;
    grid-template-rows: auto minmax(0, 1fr);
  }
  .settings-nav {
    flex-direction: row;
    overflow: auto;
    border-right: 0;
    border-bottom: var(--border);
  }
  .settings-nav button {
    width: auto;
    white-space: nowrap;
  }
}
</style>
