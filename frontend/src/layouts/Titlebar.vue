<script setup>
import { computed, onMounted, onUnmounted, ref } from "vue";
import { MoreHorizontal } from "lucide-vue-next";
import { version } from "../../../package.json";
import { api } from "../bridge/client.ts";
import icon from "../shared/assets/serverbox.ico?url";
import { dialogPages, titleNavigation } from "./navigation.js";

const props = defineProps({
  closeToTray: Boolean,
  mode: String,
  page: String,
  unread: Number,
});
const emit = defineEmits(["navigate"]);
const runtime = window.runtime;
const maximised = ref(false);
const development = ref(false);
const compact = ref(false);
const overflow = ref(false);
const moreOpen = ref(false);
const more = ref(null);

const current = computed(() =>
  dialogPages.has(props.page) ? props.page : props.mode,
);
const pageItems = computed(() =>
  titleNavigation.filter(([id]) => !dialogPages.has(id)),
);
const toolItems = computed(() =>
  titleNavigation.filter(([id]) => dialogPages.has(id)),
);

async function syncWindow() {
  maximised.value = Boolean(await runtime.WindowIsMaximised());
  compact.value = window.innerWidth < 1180;
  overflow.value = window.innerWidth < 820;
  if (!overflow.value) moreOpen.value = false;
}
function openItem(id) {
  moreOpen.value = false;
  emit("navigate", id);
}
function onPointer(event) {
  if (moreOpen.value && !more.value?.contains(event.target))
    moreOpen.value = false;
}

onMounted(async () => {
  syncWindow();
  window.addEventListener("resize", syncWindow);
  window.addEventListener("pointerdown", onPointer);
  try {
    const status = await api.ProductSettings();
    development.value = Boolean(status?.development);
  } catch {
    development.value = false;
  }
});
onUnmounted(() => {
  window.removeEventListener("resize", syncWindow);
  window.removeEventListener("pointerdown", onPointer);
});
</script>

<template>
  <div class="titlebar">
    <div class="brand" @dblclick="runtime.WindowToggleMaximise()">
      <img :src="icon" alt="" draggable="false" />
      ServerBox
      <span>v{{ version }}</span>
      <span v-if="development" class="dev">开发</span>
    </div>
    <div class="drag" @dblclick="runtime.WindowToggleMaximise()"></div>
    <div class="title-nav" role="navigation" aria-label="应用功能">
      <template v-if="!overflow">
        <button
          v-for="[id, icon, label, full] in pageItems"
          :key="id"
          type="button"
          class="item"
          :class="{ compact }"
          :aria-pressed="id === current"
          :title="full"
          :aria-label="full"
          @click="openItem(id)"
        >
          <component :is="icon" />
          <span v-if="!compact">{{ label }}</span>
          <b v-if="id === 'alerts' && unread">{{ Math.min(unread, 99) }}</b>
        </button>
        <i class="split" aria-hidden="true"></i>
        <button
          v-for="[id, icon, label, full] in toolItems"
          :key="id"
          type="button"
          class="item"
          :class="{ compact }"
          :aria-pressed="id === current"
          :title="full"
          :aria-label="full"
          @click="openItem(id)"
        >
          <component :is="icon" />
          <span v-if="!compact">{{ label }}</span>
        </button>
      </template>
      <div v-else ref="more" class="more">
        <button
          type="button"
          class="item compact"
          :aria-expanded="moreOpen"
          aria-haspopup="menu"
          title="更多功能"
          aria-label="更多功能"
          @click="moreOpen = !moreOpen"
        >
          <MoreHorizontal />
          <b v-if="unread">{{ Math.min(unread, 99) }}</b>
        </button>
        <div v-if="moreOpen" class="menu" role="menu">
          <button
            v-for="[id, icon, label, full] in titleNavigation"
            :key="id"
            type="button"
            role="menuitem"
            :aria-pressed="id === current"
            :title="full"
            @click="openItem(id)"
          >
            <component :is="icon" />{{ label }}
            <b v-if="id === 'alerts' && unread">{{ Math.min(unread, 99) }}</b>
          </button>
        </div>
      </div>
    </div>
    <div class="window-controls">
      <button
        type="button"
        class="win"
        title="最小化"
        aria-label="最小化"
        @click="runtime.WindowMinimise()"
      >
        <svg viewBox="0 0 12 12" aria-hidden="true"><path d="M1 6.5h10" /></svg>
      </button>
      <button
        type="button"
        class="win"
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
        class="win close"
        :title="closeToTray ? '隐藏到系统托盘' : '退出 ServerBox'"
        aria-label="关闭"
        @click="runtime.Quit()"
      >
        <svg viewBox="0 0 12 12" aria-hidden="true">
          <path d="m1 1 10 10M11 1 1 11" />
        </svg>
      </button>
    </div>
  </div>
</template>

<style scoped>
.titlebar {
  display: flex;
  align-items: stretch;
  height: 40px;
  flex-shrink: 0;
  background: var(--surface);
  color: var(--text);
  box-shadow: inset 0 -1px var(--line);
  user-select: none;
}
.brand,
.drag {
  --wails-draggable: drag;
  display: flex;
  align-items: center;
}
.brand {
  padding-left: 14px;
  gap: 8px;
  font-weight: 650;
  flex: none;
}
.drag {
  flex: 1;
  min-width: 16px;
}
.brand img {
  width: 22px;
  height: 22px;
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
.title-nav {
  --wails-draggable: no-drag;
  display: flex;
  flex-direction: row;
  align-items: center;
  gap: 2px;
  padding: 0 8px;
  flex: none;
  border: 0;
}
.item,
.menu button {
  --wails-draggable: no-drag;
  position: relative;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  width: auto;
  height: 28px;
  min-height: 0;
  padding: 0 8px;
  border: 0;
  border-radius: 6px;
  color: var(--muted);
  background: transparent;
  font-size: 12px;
  line-height: 1;
}
.item.compact {
  width: 30px;
  padding: 0;
}
.item:hover,
.menu button:hover {
  background: var(--hover);
  color: var(--text);
}
.item[aria-pressed="true"],
.menu button[aria-pressed="true"] {
  background: var(--selected);
  color: var(--blue);
}
.title-nav svg,
.menu svg {
  width: 15px;
  height: 15px;
  flex: none;
  stroke-width: 1.7;
}
.split {
  width: 1px;
  height: 16px;
  margin: 0 4px;
  background: var(--line);
  flex: none;
}
.item b,
.menu b {
  min-width: 16px;
  padding: 0 4px;
  border-radius: 9px;
  background: var(--danger);
  color: var(--on-accent);
  font-size: 11px;
  line-height: 16px;
}
.item.compact b,
.more > .item b {
  position: absolute;
  top: 1px;
  right: 0;
}
.more {
  position: relative;
}
.menu {
  position: absolute;
  top: calc(100% + 6px);
  right: 0;
  z-index: 20;
  display: grid;
  min-width: 156px;
  padding: 6px;
  border: var(--border);
  border-radius: 8px;
  background: var(--surface);
  box-shadow: 0 10px 24px #0006;
}
.menu button {
  justify-content: flex-start;
  width: 100%;
}
.menu b {
  margin-left: auto;
}
.window-controls {
  display: flex;
  align-items: stretch;
  flex: none;
  border-left: var(--border);
}
.win {
  --wails-draggable: no-drag;
  width: 46px;
  height: 40px;
  padding: 0;
  border-radius: 0;
  outline-offset: -3px;
}
.win svg {
  width: 12px;
  height: 12px;
  stroke: currentColor;
  stroke-width: 1;
  fill: none;
}
.win.close:hover {
  background: var(--danger);
  color: var(--canvas);
}
</style>
