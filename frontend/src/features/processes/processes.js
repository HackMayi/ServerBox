import { computed, ref, shallowRef, watch, onBeforeUnmount } from "vue";

export function useSnapshot(props, fetchRows, reset, paused) {
  const rows = shallowRef([]),
    loading = ref(false),
    error = ref(""),
    notice = ref(""),
    updated = ref(""),
    interval = ref(0);
  const host = computed(
    () => props.server?.Name || props.server?.Host || "SSH",
  );
  const connected = computed(() => !!props.id && props.active);
  let generation = 0,
    timer;
  function schedule() {
    clearTimeout(timer);
    if (connected.value && interval.value && !loading.value && !paused?.value)
      timer = setTimeout(refresh, interval.value * 1000);
  }
  async function refresh() {
    if (!connected.value || loading.value || paused?.value) return;
    const current = generation;
    loading.value = true;
    clearTimeout(timer);
    try {
      const result = await fetchRows(props.id);
      if (current !== generation) return;
      rows.value = result || [];
      updated.value = new Date().toLocaleTimeString();
      error.value = "";
    } catch (e) {
      if (current === generation) error.value = String(e);
    } finally {
      if (current === generation) {
        loading.value = false;
        schedule();
      }
    }
  }
  function invalidate() {
    generation++;
    clearTimeout(timer);
    loading.value = false;
    rows.value = [];
    updated.value = error.value = notice.value = "";
    reset();
  }
  watch(
    [() => props.id, () => props.active],
    () => {
      invalidate();
      refresh();
    },
    { immediate: true, flush: "sync" },
  );
  watch(paused ? [interval, paused] : interval, schedule);
  onBeforeUnmount(invalidate);
  return {
    rows,
    loading,
    error,
    notice,
    updated,
    interval,
    host,
    connected,
    refresh,
  };
}
