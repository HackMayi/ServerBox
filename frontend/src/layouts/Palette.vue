<script setup>
import { computed, ref, nextTick, watch } from "vue";
import {
  Plus,
  Sun,
  Moon,
  Clock3,
  Search,
  Server,
  SquareTerminal,
  Copy,
  X,
} from "lucide-vue-next";
import { navigation, matchCommands } from "./navigation.js";
import { appearance } from "../shared/theme/theme.js";
const props = defineProps(["servers", "tabs", "current", "loaded"]);
const emit = defineEmits([
  "navigate",
  "connect",
  "select",
  "add",
  "duplicate",
  "closeTab",
]);
const dialog = ref(),
  input = ref(),
  query = ref(""),
  selected = ref(0),
  list = ref();
const entries = computed(() => [
  ...(props.loaded
    ? [
        {
          label: "添加服务器",
          icon: Plus,
          hint: "Ctrl Shift N",
          run: () => emit("add"),
        },
      ]
    : []),
  ...props.tabs.map((t) => ({
    label: "切换到 " + (t.label || t.server.Name),
    icon: SquareTerminal,
    hint: t.state,
    run: () => emit("select", t.id),
  })),
  ...(props.current
    ? [
        {
          label: "复制当前会话",
          icon: Copy,
          hint: "Ctrl Shift T",
          run: () => emit("duplicate"),
        },
        {
          label: "关闭当前会话",
          icon: X,
          hint: "Ctrl Shift W",
          run: () => emit("closeTab"),
        },
      ]
    : []),
  ...navigation.map(([id, icon, , label]) => ({
    label,
    icon,
    keywords: id + " 打开 查看",
    hint: "工作区",
    run: () => emit("navigate", id),
  })),
  ...[
    ["light", Sun, "浅色"],
    ["dark", Moon, "深色"],
    ["auto", Clock3, "自动"],
  ].map(([mode, icon, name]) => ({
    label: "切换" + name + "主题",
    icon,
    hint: "外观",
    run: () => (appearance.value.mode = mode),
  })),
  ...props.servers.map((s) => ({
    label: "连接 " + s.Name,
    icon: Server,
    keywords: s.Group,
    hint: s.User + "@" + s.Host,
    run: () => emit("connect", s),
  })),
]);
const results = computed(() => matchCommands(entries.value, query.value));
watch(query, () => {
  selected.value = 0;
  if (list.value) list.value.scrollTop = 0;
});
function move(delta) {
  const n = results.value.length;
  if (!n) return;
  selected.value = (selected.value + n + delta) % n;
  list.value.children[selected.value]?.scrollIntoView({ block: "nearest" });
}
function choose(item) {
  if (!item) return;
  dialog.value.close();
  item.run();
}
function open() {
  query.value = "";
  selected.value = 0;
  dialog.value.showModal();
  nextTick(() => {
    list.value.scrollTop = 0;
    input.value.focus();
  });
}
defineExpose({ open });
</script>
<template>
  <dialog
    ref="dialog"
    class="palette"
    aria-label="全局命令面板"
    @keydown.down.prevent="move(1)"
    @keydown.up.prevent="move(-1)"
  >
    <div class="bar">
      <Search /><input
        ref="input"
        v-model="query"
        placeholder="搜索服务器、会话或功能"
        @keydown.enter="!$event.isComposing && choose(results[selected])"
      /><button title="关闭" @click="dialog.close()">Esc</button>
    </div>
    <div ref="list" class="results">
      <button
        v-for="(item, i) in results"
        :key="i"
        :class="{ picked: i === selected }"
        @click="choose(item)"
      >
        <component :is="item.icon" /><span>{{ item.label }}</span
        ><small>{{ item.hint }}</small>
      </button>
      <p v-if="!results.length">没有匹配项</p>
    </div>
  </dialog>
</template>
<style scoped>
.palette {
  width: min(590px, 85vw);
  padding: 10px;
  background: var(--surface);
  color: var(--text);
}
.bar {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 5px 6px 12px;
  border-bottom: var(--border);
}
.results {
  max-height: 48vh;
  overflow: auto;
  padding: 6px;
}
.results button {
  width: 100%;
  justify-content: flex-start;
  padding: 11px;
}
.picked {
  color: var(--blue);
  background: var(--selected);
}
small {
  margin-left: auto;
  max-width: 50%;
}
span,
small {
  overflow: hidden;
  text-overflow: ellipsis;
}
.results p {
  padding: 18px;
}
</style>
