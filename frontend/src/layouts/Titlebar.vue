<script setup>
import { onMounted, onUnmounted, ref } from "vue";
import { version } from "../../../package.json";
import { api } from "../bridge/client.ts";
import icon from "../shared/assets/serverbox.ico?url";

defineProps({ closeToTray: Boolean });
const runtime = window.runtime;
const maximised = ref(false);
const development = ref(false);

async function syncWindow() {
  maximised.value = await runtime.WindowIsMaximised();
}

onMounted(async () => {
  syncWindow();
  window.addEventListener("resize", syncWindow);
  try {
    const status = await api.ProductSettings();
    development.value = Boolean(status?.development);
  } catch {
    development.value = false;
  }
});
onUnmounted(() => window.removeEventListener("resize", syncWindow));
</script>

<template>
  <div class="titlebar">
    <div class="brand" @dblclick="runtime.WindowToggleMaximise()">
      <img :src="icon" alt="" draggable="false" />
      ServerBox
      <span>v{{ version }}</span>
      <span v-if="development" class="dev">开发</span>
    </div>
    <button
      type="button"
      title="最小化"
      aria-label="最小化"
      @click="runtime.WindowMinimise()"
    >
      <svg viewBox="0 0 12 12" aria-hidden="true"><path d="M1 6.5h10" /></svg>
    </button>
    <button
      type="button"
      :title="maximised ? '还原' : '最大化'"
      :aria-label="maximised ? '还原' : '最大化'"
      @click="runtime.WindowToggleMaximise()"
    >
      <svg viewBox="0 0 12 12" aria-hidden="true">
        <path v-if="maximised" d="M3.5 3.5v-2h7v7h-2 M1.5 3.5h7v7h-7z" />
        <path v-else d="M1.5 1.5h9v9h-9z" />
      </svg>
    </button>
    <button
      type="button"
      class="close"
      :title="closeToTray ? '隐藏到系统托盘' : '退出 ServerBox'"
      aria-label="关闭"
      @click="runtime.Quit()"
    >
      <svg viewBox="0 0 12 12" aria-hidden="true">
        <path d="m1 1 10 10M11 1 1 11" />
      </svg>
    </button>
  </div>
</template>

<style scoped>
.titlebar {
  display: flex;
  height: 40px;
  flex-shrink: 0;
  background: var(--surface);
  color: var(--text);
  box-shadow: inset 0 -1px var(--line);
  user-select: none;
}
.brand {
  --wails-draggable: drag;
  display: flex;
  align-items: center;
  flex: 1;
  padding-left: 14px;
  gap: 8px;
  font-weight: 650;
}
.brand img {
  width: 24px;
  height: 24px;
}
.brand span {
  color: var(--muted);
  font:
    12px Consolas,
    monospace;
}
.brand .dev {
  padding: 1px 6px;
  border: var(--border);
  border-radius: 999px;
  color: var(--blue);
  font: 11px/1.4 inherit;
}
.titlebar button {
  --wails-draggable: no-drag;
  width: 46px;
  border-radius: 0;
  outline-offset: -3px;
}
.titlebar svg {
  width: 12px;
  height: 12px;
  stroke: currentColor;
  stroke-width: 1;
  fill: none;
}
.titlebar .close:hover {
  background: var(--danger);
  color: var(--canvas);
}
</style>
