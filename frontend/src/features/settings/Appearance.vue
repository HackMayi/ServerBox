<script setup>
import { ref, watch, computed } from "vue";
import { Sun, Moon, Clock3, Check } from "lucide-vue-next";
import {
  appearance,
  activeTheme,
  validTimes,
} from "../../shared/theme/theme.js";
const options = [
  ["light", "浅色", Sun],
  ["dark", "深色", Moon],
  ["auto", "自动", Clock3],
];
const light = ref(appearance.value.light),
  dark = ref(appearance.value.dark);
const valid = computed(() => validTimes(light.value, dark.value));
watch([light, dark], () => {
  if (valid.value)
    appearance.value = {
      mode: appearance.value.mode,
      light: light.value,
      dark: dark.value,
    };
});
</script>
<template>
  <div class="appearance">
    <div class="row">
      <strong>外观</strong
      ><small
        >当前为{{ activeTheme === "dark" ? "深色" : "浅色" }} · 自动保存</small
      >
    </div>
    <div class="modes" role="group" aria-label="主题模式">
      <button
        type="button"
        v-for="[mode, label, icon] in options"
        :key="mode"
        :aria-pressed="appearance.mode === mode"
        @click="appearance.mode = mode"
      >
        <component :is="icon" />{{ label
        }}<Check v-if="appearance.mode === mode" />
      </button>
    </div>
    <template v-if="appearance.mode === 'auto'"
      ><div class="pair">
        <label>切换为浅色<input type="time" v-model="light" required /></label
        ><label>切换为深色<input type="time" v-model="dark" required /></label>
      </div>
      <small v-if="valid"
        >跟随电脑本地时间，下次{{
          activeTheme === "light"
            ? `于 ${dark} 切换深色`
            : `于 ${light} 切换浅色`
        }}。</small
      ><small v-else role="alert" class="danger"
        >请填写两个不同的时间。暂时沿用上次的设置。</small
      ></template
    >
  </div>
</template>
<style scoped>
.appearance {
  display: grid;
  gap: 12px;
  border-bottom: var(--border);
  padding-bottom: 16px;
}
.modes {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 8px;
}
.modes button {
  background: var(--raised);
  border: var(--border);
  padding: 11px 6px;
}
.modes button:hover {
  background: var(--hover);
}
.modes button[aria-pressed="true"] {
  border-color: var(--blue);
  color: var(--blue);
  background: var(--selected);
}
.appearance small {
  font-size: 12px;
}
.appearance .pair {
  grid-template-columns: 1fr 1fr;
}
</style>
