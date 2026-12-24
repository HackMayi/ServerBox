<script setup>
import { navigation } from "./navigation.js";
defineProps(["mode", "files", "count", "unread"]);
defineEmits(["navigate"]);
</script>
<template>
  <div class="rail" role="navigation" aria-label="工作区">
    <button
      v-for="[id, icon, label, full] in navigation"
      :key="id"
      :aria-pressed="id === (mode === 'terminal' && files ? 'files' : mode)"
      :title="full"
      :aria-label="full"
      @click="$emit('navigate', id)"
    >
      <component :is="icon" /><span>{{ label }}</span
      ><b v-if="id === 'tunnels' && count">{{ count }}</b
      ><b v-if="id === 'alerts' && unread" class="badge">{{
        Math.min(unread, 99)
      }}</b>
    </button>
  </div>
</template>
<style scoped>
.rail {
  display: flex;
  flex-direction: column;
  flex: 0 0 61px;
  height: 100%;
  padding: 5px;
  gap: 2px;
  background: var(--canvas);
  border-right: var(--border);
  overflow: auto;
  scrollbar-width: none;
}
.rail button {
  display: flex;
  flex: 1 0 41px;
  max-height: 56px;
  flex-direction: column;
  position: relative;
  color: var(--muted);
  font-size: 12px;
  gap: 2px;
  padding: 2px 0;
}
.rail svg {
  width: 18px;
  height: 18px;
}
.rail button[aria-pressed="true"] {
  background: var(--selected);
  color: var(--blue);
  box-shadow: inset 2px 0 var(--blue);
}
.rail button:hover {
  color: var(--text);
}
.rail button:last-child {
  margin-top: auto;
}
.rail b {
  position: absolute;
  right: 2px;
  top: 0;
  background: var(--green);
  color: var(--on-accent);
  border-radius: 9px;
  padding: 0 4px;
}
.rail .badge {
  background: var(--danger);
}
@media (max-height: 740px) {
  .rail button {
    flex-basis: 30px;
  }
  .rail span {
    display: none;
  }
  .rail svg {
    width: 19px;
    height: 19px;
  }
}
</style>
