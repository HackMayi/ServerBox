import { defineStore } from "pinia";
import { computed, ref } from "vue";
import type { Server, Session } from "../types/index.ts";
import { isConnected } from "../features/terminal/sessionState.ts";
export const useSessionStore = defineStore("sessions", () => {
  // Credentials and server keys are memory-only; this store has no persistence subscription.
  const servers = ref<Server[]>([]);
  const tabs = ref<Session[]>([]);
  const selected = ref("");
  const current = computed(() =>
    tabs.value.find((tab) => tab.id === selected.value),
  );
  const online = computed(() => isConnected(current.value?.state));
  return { servers, tabs, selected, current, online };
});
