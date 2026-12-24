<script setup>
import { api as bridgeApi } from "../../bridge/client.ts";
import { ref, computed } from "vue";
import { Network, RefreshCw, Copy } from "lucide-vue-next";
import { useSnapshot } from "./processes.js";
const props = defineProps({ id: String, server: Object, active: Boolean });
const emit = defineEmits(["process", "tunnel"]);
const query = ref(""),
  protocol = ref(""),
  sort = ref("Port"),
  selected = ref("");
let epoch = 0;
const {
  rows,
  loading,
  error,
  notice,
  updated,
  interval,
  host,
  connected,
  refresh,
} = useSnapshot(
  props,
  (id) => bridgeApi.ListPorts(id),
  () => {
    epoch++;
    selected.value = "";
    query.value = "";
  },
);
const visible = computed(() => {
  const q = query.value.trim().toLowerCase();
  return rows.value
    .filter(
      (p) =>
        (!protocol.value || p.Protocol === protocol.value) &&
        [
          p.Protocol,
          p.Port,
          p.Address,
          ...p.Owners.map((o) => `${o.Name} ${o.PID}`),
        ]
          .join(" ")
          .toLowerCase()
          .includes(q),
    )
    .sort((a, b) =>
      sort.value === "Port"
        ? a.Port - b.Port
        : sort.value === "Address"
          ? a.Address.localeCompare(b.Address)
          : b.Recv - a.Recv,
    );
});
const key = (p) =>
  `${p.Protocol}/${p.Address}/${p.Port}/${p.Owners.map((o) => o.PID)}`;
const detail = computed(() =>
  visible.value.find((p) => key(p) === selected.value),
);
async function copy(text) {
  const current = epoch;
  try {
    await window.runtime.ClipboardSetText(String(text));
    if (epoch === current) notice.value = `已复制 ${text}`;
  } catch {
    if (epoch === current) notice.value = "复制失败，请检查剪贴板权限";
  }
}
function tunnel(p) {
  if (connected.value && p.Protocol === "TCP" && p.Host)
    emit("tunnel", p.Port, p.Host);
}
</script>
<template>
  <section class="snapshot">
    <header>
      <Network :size="18" /><strong>监听端口</strong
      ><span class="grow" :title="host">{{ host }}</span
      ><select v-model="interval" aria-label="自动刷新">
        <option :value="0">手动刷新</option>
        <option v-for="s in [5, 15, 30]" :key="s" :value="s">
          每 {{ s }} 秒
        </option></select
      ><button :disabled="!connected || loading" @click="refresh">
        <RefreshCw :size="14" />刷新
      </button>
    </header>
    <div class="tools">
      <input
        type="search"
        class="grow"
        v-model="query"
        placeholder="搜索端口、地址、进程或 PID"
        aria-label="搜索端口"
      /><select v-model="protocol" aria-label="协议">
        <option value="">全部协议</option>
        <option>TCP</option>
        <option>UDP</option></select
      ><select v-model="sort" aria-label="端口排序">
        <option value="Port">端口 ↑</option>
        <option value="Address">地址 ↑</option>
        <option value="Recv">接收队列 ↓</option>
      </select>
    </div>
    <p v-if="error" role="alert">{{ error }}</p>
    <p v-if="notice" role="status">
      {{ notice }} <button @click="notice = ''">关闭</button>
    </p>
    <div class="list">
      <div class="grid labels">
        <span>协议</span><span>端口</span><span>监听地址</span
        ><span>进程 / PID</span><span>操作</span>
      </div>
      <div
        v-for="(p, i) in visible"
        :key="key(p) + ':' + i"
        class="grid row"
        :class="{ chosen: detail === p }"
      >
        <span>{{ p.Protocol }}</span><button
          :aria-label="`复制端口 ${p.Port}`"
          @click="copy(p.Port)"
        >
          {{ p.Port }} <Copy :size="12" />
        </button>
        <button
          :title="p.Address + ' · 查看详情'"
          @click="selected = detail === p ? '' : key(p)"
        >
          <span>{{ p.Address }}</span>
        </button>
        <button
          v-if="p.Owners.length"
          :title="p.Owners[0].Name"
          @click="emit('process', p.Owners[0].PID)"
        >
          <span>{{ p.Owners[0].Name }}</span>{{ p.Owners[0].PID }}</button
        ><span v-else>不可见</span>
        <button @click="selected = detail === p ? '' : key(p)">
          {{ detail === p ? "收起" : "详情" }}
        </button>
      </div>
      <p v-if="!visible.length">
        {{
          !connected
            ? "等待 SSH 连接"
            : loading
              ? "正在读取监听端口…"
              : "没有匹配的监听端口"
        }}
      </p>
    </div>
    <aside v-if="detail">
      <div class="tools">
        <strong class="grow" :title="detail.Address"
          >{{ detail.Protocol }} · {{ detail.Address }}:{{
            detail.Port
          }}</strong
        ><button @click="copy(`${detail.Address}:${detail.Port}`)">
          复制地址</button
        ><button
          v-if="detail.Protocol === 'TCP'"
          :disabled="!detail.Host"
          :title="detail.Host || '此地址无法直接转发'"
          @click="tunnel(detail)"
        >
          TCP 隧道</button
        ><button aria-label="关闭详情" @click="selected = ''">×</button>
      </div>
      <p>
        {{ detail.State }} · 接收队列 {{ detail.Recv }} · 发送队列
        {{ detail.Send }}
      </p>
      <div class="tools owners">
        <button
          v-for="o in detail.Owners"
          :key="o.PID"
          @click="emit('process', o.PID)"
        >
          {{ o.Name }} · PID {{ o.PID }}</button
        ><span v-if="!detail.Owners.length">当前用户看不到关联进程信息</span>
      </div>
    </aside>
    <footer>
      {{ visible.length }} / {{ rows.length }} 个监听端口 ·
      {{ loading ? "刷新中…" : updated || "尚未刷新" }}
    </footer>
  </section>
</template>
<style scoped src="./processes.css"></style>
<style scoped>
.grid {
  grid-template-columns: 42px 76px minmax(0, 1fr) minmax(0, 1fr) 48px;
}
.row button {
  border: 0;
  background: transparent;
  justify-content: start;
  padding: 0 3px;
  min-width: 0;
  color: var(--blue);
}
.row button:hover {
  text-decoration: underline;
}
.owners {
  flex-wrap: wrap;
}
</style>
