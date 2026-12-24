<script setup>
import { computed, ref, useId } from "vue";
import { Check, ChevronDown, Folder } from "lucide-vue-next";
const model = defineModel({ type: String, default: "" });
const props = defineProps({ groups: { type: Array, default: () => [] } });
const id = useId();
const field = ref(null);
const open = ref(false);
const query = ref("");
const active = ref(-1);
const options = computed(() =>
  [
    ...new Set(
      ["默认分组", ...props.groups].map((g) => g?.trim()).filter(Boolean),
    ),
  ].filter((g) =>
    g.toLocaleLowerCase().includes(query.value.toLocaleLowerCase()),
  ),
);
function expand() {
  query.value = "";
  active.value = -1;
  open.value = true;
}
function choose(value) {
  model.value = value;
  open.value = false;
  field.value?.focus();
}
function keydown(event) {
  if (["ArrowDown", "ArrowUp"].includes(event.key)) {
    event.preventDefault();
    if (!open.value) expand();
    const count = options.value.length;
    if (!count) return;
    active.value =
      active.value < 0
        ? event.key === "ArrowDown"
          ? 0
          : count - 1
        : (active.value + (event.key === "ArrowDown" ? 1 : -1) + count) % count;
    return;
  }
  if (event.key === "Enter" && open.value) {
    event.preventDefault();
    if (active.value >= 0) choose(options.value[active.value]);
    else open.value = false;
  }
  if (event.key === "Escape" && open.value) {
    event.preventDefault();
    event.stopPropagation();
    open.value = false;
  }
}
function blur(event) {
  if (!event.currentTarget.contains(event.relatedTarget)) open.value = false;
}
</script>
<template>
  <div class="group-picker" @focusout="blur">
    <div class="group-control" :class="{ expanded: open }">
      <input
        :id="id"
        ref="field"
        v-model="model"
        aria-label="分组"
        role="combobox"
        aria-autocomplete="list"
        :aria-expanded="open"
        :aria-controls="`${id}-options`"
        :aria-activedescendant="
          open && active >= 0 ? `${id}-${active}` : undefined
        "
        autocomplete="off"
        placeholder="选择或输入新分组"
        @click="expand"
        @input="
          query = model.trim();
          open = true;
          active = -1;
        "
        @keydown="keydown"
      />
      <button
        type="button"
        aria-label="显示分组列表"
        :aria-expanded="open"
        @mousedown.prevent
        @click="open ? (open = false) : (field?.focus(), expand())"
      >
        <ChevronDown :class="{ rotated: open }" />
      </button>
    </div>
    <div
      v-if="open"
      :id="`${id}-options`"
      class="group-options"
      role="listbox"
      aria-label="已有分组"
    >
      <div class="group-caption">
        已有分组 <span>{{ options.length }}</span>
      </div>
      <button
        v-for="(group, index) in options"
        :id="`${id}-${index}`"
        :key="group"
        type="button"
        role="option"
        tabindex="-1"
        :aria-selected="model === group"
        :class="{ highlighted: index === active }"
        @mousedown.prevent
        @click="choose(group)"
      >
        <Folder /><span>{{ group }}</span
        ><Check v-if="model === group" />
      </button>
      <div v-if="!options.length" class="group-empty">
        暂无匹配分组，保存时将使用输入的新分组
      </div>
    </div>
  </div>
</template>
<style scoped>
.group-picker {
  position: relative;
  min-width: 0;
}
.group-control {
  display: flex;
  align-items: center;
  border: var(--border);
  border-radius: 7px;
  background: var(--surface);
}
.group-control:focus-within {
  border-color: var(--blue);
  box-shadow: 0 0 0 3px color-mix(in srgb, var(--blue) 15%, transparent);
}
.group-control input {
  flex: 1;
  width: 100%;
  min-width: 0;
  padding: 8px 11px;
  border: none;
  background: transparent;
  box-shadow: none;
  outline: none;
  color: var(--text);
  font: inherit;
}
.group-control button {
  flex: none;
  padding: 8px;
  margin-right: 3px;
  background: transparent;
  color: var(--muted);
}
.rotated {
  transform: rotate(180deg);
}
.group-options {
  position: absolute;
  top: calc(100% + 6px);
  left: 0;
  right: 0;
  z-index: 5;
  max-height: 240px;
  overflow: auto;
  padding: 5px;
  border: var(--border);
  border-radius: 9px;
  background: var(--surface);
  color: var(--text);
  box-shadow: 0 8px 24px color-mix(in srgb, var(--text) 12%, transparent);
  scrollbar-width: thin;
  scrollbar-color: var(--line) transparent;
}
.group-caption {
  display: flex;
  justify-content: space-between;
  padding: 6px 8px;
  color: var(--muted);
  font-size: 11px;
}
.group-options button {
  width: 100%;
  justify-content: flex-start;
  gap: 8px;
  padding: 8px;
  background: transparent;
  font-size: 13px;
  border-radius: 5px;
}
.group-options button span {
  flex: 1;
  text-align: left;
  overflow-wrap: anywhere;
  white-space: normal;
}
.group-options button[aria-selected="true"] {
  background: var(--selected);
  color: var(--blue);
}
.group-options button:is(:hover, .highlighted) {
  background: var(--hover);
}
.group-empty {
  padding: 10px 8px;
  color: var(--muted);
  font-size: 12px;
  line-height: 1.6;
}
</style>
