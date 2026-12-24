import { ref } from "vue";

export function useSSHConfigImport({ api, servers, notify }) {
  const preview = ref(null);
  const selected = ref([]);
  const busy = ref(false);
  const error = ref("");
  async function choose() {
    if (busy.value) return;
    busy.value = true;
    error.value = "";
    preview.value = null;
    selected.value = [];
    try {
      preview.value = await api.SSHConfigOpen();
      selected.value =
        preview.value?.Hosts.filter((h) => !h.Issues.length).map(
          (h) => h.Alias,
        ) || [];
    } catch (e) {
      error.value = String(e);
    } finally {
      busy.value = false;
    }
  }
  async function confirm() {
    if (busy.value || !preview.value || !selected.value.length) return;
    busy.value = true;
    error.value = "";
    try {
      servers.value = await api.SSHConfigImport(preview.value.Token, [
        ...selected.value,
      ]);
      preview.value = null;
      selected.value = [];
      notify("SSH Config 已导入，关联跳板已一并保存", true);
    } catch (e) {
      error.value = String(e);
    } finally {
      busy.value = false;
    }
  }
  return { preview, selected, busy, error, choose, confirm };
}
