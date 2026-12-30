<script setup>
import { computed } from "vue";
import { Archive, Server, Terminal, Users } from "lucide-vue-next";

const props = defineProps({ status: { type: Object, required: true } });
const page = defineModel({ type: String, required: true });
const sections = computed(() => {
  const { profile, servers, members, sessions } = props.status;
  const admin = profile.role === "admin";
  return [
    {
      id: "servers",
      label: admin ? "服务器" : "已授权服务器",
      icon: Server,
      count: servers?.length ?? 0,
    },
    ...(admin
      ? [
          {
            id: "members",
            label: "成员与授权",
            icon: Users,
            count: members?.length ?? 0,
          },
          {
            id: "sessions",
            label: "当前会话",
            icon: Terminal,
            count: sessions?.length ?? 0,
          },
        ]
      : []),
    { id: "backup", label: "网关备份", icon: Archive },
  ];
});
</script>
<template>
  <div class="workspace">
    <nav aria-label="团队管理">
      <button
        v-for="item in sections"
        :key="item.id"
        type="button"
        :aria-current="page === item.id ? 'page' : undefined"
        @click="page = item.id"
      >
        <component :is="item.icon" aria-hidden="true" />{{ item.label }}
        <span v-if="item.count != null">{{ item.count }}</span>
      </button>
    </nav>
    <div class="pane" :key="page"><slot /></div>
  </div>
</template>
<style scoped>
.workspace {
  display: grid;
  grid-template-columns: 176px minmax(0, 1fr);
  margin-top: 18px;
  border: var(--border);
  border-radius: 10px;
  overflow: hidden;
  background: var(--surface);
}
.workspace nav {
  align-items: stretch;
  border-top: none;
  border-right: var(--border);
  background: var(--canvas);
  padding: 12px;
  gap: 4px;
}
.workspace nav button {
  display: flex;
  gap: 8px;
  min-height: 40px;
  padding: 8px 10px;
  background: transparent;
  color: var(--muted);
  font-size: 14px;
  border: none;
}
.workspace nav button:hover {
  background: var(--hover);
  color: var(--text);
}
.workspace nav button[aria-current] {
  background: var(--selected);
  color: var(--blue);
}
nav span {
  margin-left: auto;
  font:
    13px Consolas,
    monospace;
}
.pane {
  min-width: 0;
  padding: 20px;
  min-height: 270px;
}
@container (max-width: 760px) {
  .workspace {
    grid-template-columns: minmax(0, 1fr);
  }
  .workspace nav {
    flex-direction: row;
    flex-wrap: wrap;
    border-right: none;
    border-bottom: var(--border);
    padding: 8px;
  }
  .workspace nav button {
    width: auto;
    flex: 1 1 auto;
    justify-content: center;
  }
  .pane {
    padding: 14px;
    min-height: 0;
  }
}
</style>
