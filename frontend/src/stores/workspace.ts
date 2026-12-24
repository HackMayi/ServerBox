import { defineStore } from "pinia";
import { ref } from "vue";
export type Layout = "single" | "columns" | "rows" | "quad";
export const useWorkspaceStore = defineStore("workspace", () => {
  const mode = ref("overview");
  const layout = ref<Layout>("single");
  const slots = ref<string[]>([]);
  const ratios = ref({ x: 50, y: 50 });
  const left = ref(true);
  const right = ref(true);
  return { mode, layout, slots, ratios, left, right };
});
