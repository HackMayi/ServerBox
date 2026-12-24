<script>
// replaceSession retains the server object. Duplicate tabs receive distinct copies.
const resumeByTab = new WeakMap();
</script>
<script setup>
import { api as bridgeApi } from "../../bridge/client.ts";
import { computed, inject, onBeforeUnmount, ref, watch, toRaw } from "vue";
import { ArrowRight, Plus, Network } from "lucide-vue-next";
const props = defineProps({
  preset: Object,
  id: { type: String, required: true },
  server: { type: Object, required: true },
  active: Boolean,
});
const emit = defineEmits(["count"]);
const api = bridgeApi;
const { feedback } = inject("workspace");
const rows = ref([]),
  online = ref(false),
  busy = ref(false),
  message = ref(""),
  loadError = ref(""),
  editing = ref(false),
  deleting = ref(null);
const blank = () => ({
  localPort: "",
  host: "127.0.0.1",
  remotePort: "",
  restore: false,
});
const draft = ref(blank());
const count = computed(() => rows.value.filter((r) => r.running).length);
const connections = computed(() =>
  rows.value.reduce((n, r) => n + r.connections, 0),
);
let current;
function schedule(view, delay = props.active ? 1500 : 4000) {
  if (current !== view) return;
  clearTimeout(view.timer);
  view.timer = setTimeout(() => update(view), delay);
}
async function update(view, action) {
  if (current !== view || view.loading) return;
  view.loading = true;
  clearTimeout(view.timer);
  if (action) {
    busy.value = true;
    message.value = "";
    try {
      await action(view);
    } catch (err) {
      if (current === view) feedback.value.show("隧道操作失败", String(err));
    }
  }
  try {
    let list = await api.ListTunnels(view.id, view.key);
    if (current !== view) return;
    if (list.online && !view.ready) {
      view.ready = true;
      const failures = [];
      for (const row of list.items) {
        const c = row.config;
        if (
          row.running ||
          !c.restore ||
          view.wanted.get(c.localPort) !== route(c)
        )
          continue;
        try {
          await api.StartTunnel(view.id, view.key, c);
        } catch (err) {
          failures.push(`${c.localPort} 恢复失败 · ${err}`);
          view.wanted.delete(c.localPort);
        }
        if (current !== view) return;
      }
      if (failures.length) message.value = failures.join(" / ");
      if (view.wanted.size || failures.length)
        list = await api.ListTunnels(view.id, view.key);
    }
    if (current !== view) return;
    online.value = list.online;
    rows.value = list.items;
    loadError.value = "";
    if (list.online) {
      view.wanted.clear();
      for (const r of list.items)
        if (r.running && r.config.restore)
          view.wanted.set(r.config.localPort, route(r.config));
    }
    emit("count", count.value);
  } catch (err) {
    if (current === view) loadError.value = String(err);
  } finally {
    view.loading = false;
    if (current === view) {
      const pending = view.pending;
      view.pending = null;
      if (pending) update(view, pending);
      else {
        busy.value = false;
        schedule(view);
      }
    }
  }
}
function route(c) {
  return JSON.stringify([c.host, c.remotePort]);
}
function run(action) {
  const view = current;
  if (busy.value) return;
  if (view.loading) {
    busy.value = true;
    view.pending = action;
    return;
  }
  update(view, action);
}
function save() {
  const config = { ...draft.value, host: draft.value.host.trim() };
  run(async (v) => {
    await api.AddTunnel(v.key, config);
    if (v === current) {
      editing.value = false;
      draft.value = blank();
    }
  });
}
function toggle(row) {
  const c = row.config;
  run(async (v) => {
    if (row.running) {
      await api.StopTunnel(v.id, c.localPort);
      v.wanted.delete(c.localPort);
    } else {
      await api.StartTunnel(v.id, v.key, c);
      if (c.restore) v.wanted.set(c.localPort, route(c));
    }
  });
}
function remove(port) {
  run(async (v) => {
    await api.DeleteTunnel(v.key, port);
    v.wanted.delete(port);
    if (v === current) deleting.value = null;
  });
}
watch(
  () => [props.id, props.server.ID],
  ([id, key]) => {
    clearTimeout(current?.timer);
    const tab = toRaw(props.server);
    let state = resumeByTab.get(tab);
    if (state?.key !== key) {
      state = { key, wanted: new Map() };
      resumeByTab.set(tab, state);
    }
    current = { id, key, wanted: state.wanted };
    rows.value = [];
    online.value = busy.value = editing.value = false;
    deleting.value = null;
    message.value = loadError.value = "";
    draft.value = blank();
    emit("count", 0);
    update(current);
  },
  { immediate: true },
);
watch(
  () => props.active,
  (active) => {
    if (active) schedule(current, 0);
  },
);
watch(
  () => props.preset,
  (value) => {
    if (!value) return;
    draft.value = {
      ...blank(),
      host: value.host,
      localPort: value.port,
      remotePort: value.port,
    };
    deleting.value = null;
    editing.value = true;
  },
  { immediate: true },
);
onBeforeUnmount(() => {
  clearTimeout(current?.timer);
  current = null;
});
</script>
<template>
  <section class="tunnels" aria-label="SSH 本地端口转发">
    <div class="inner">
      <div class="heading">
        <Network :size="19" /><strong>本地端口转发</strong
        ><button
          class="accent"
          :disabled="busy"
          @click="
            editing = !editing;
            deleting = null;
          "
        >
          <Plus v-if="!editing" :size="15" />{{ editing ? "收起" : "新增隧道" }}
        </button>
      </div>
      <div class="summary">
        <span :class="{ live: online }">{{
          online ? "SSH 已连接" : "等待 SSH 连接"
        }}</span><span>{{ count }} 运行中</span
        ><span>{{ connections }} 个连接</span>
      </div>
      <p class="hint">仅监听本机 127.0.0.1。接入后由 SSH 服务器连接目标。</p>
      <div v-if="loadError || message" role="alert">
        {{ loadError || message }}
        <button v-if="!loadError" @click="message = ''">关闭</button>
      </div>
      <form
        v-if="editing"
        @submit.prevent="save"
        @keydown.esc="editing = false"
      >
        <div class="fields">
          <label
            >本地端口<input
              required
              type="number"
              min="1"
              max="65535"
              v-model.number="draft.localPort"
              placeholder="15432" /></label
          ><label
            >目标主机<input
              required
              maxlength="255"
              v-model="draft.host"
              spellcheck="false" /></label
          ><label
            >目标端口<input
              required
              type="number"
              min="1"
              max="65535"
              v-model.number="draft.remotePort"
              placeholder="5432"
          /></label>
        </div>
        <div class="actions">
          <label class="check"
            ><input
              type="checkbox"
              v-model="draft.restore"
            />本标签重连后恢复运行</label
          ><button
            type="button"
            :disabled="busy"
            @click="
              editing = false;
              draft = blank();
            "
          >
            取消</button
          ><button class="accent" :disabled="busy">仅保存</button>
        </div>
      </form>
      <div class="empty" v-if="!rows.length && !editing && !loadError">
        暂无隧道，点击「新增隧道」保存第一条转发规则。
      </div>
      <article v-for="{ config: c, ...status } in rows" :key="c.localPort">
        <div class="route">
          <code
            >127.0.0.1:<b>{{ c.localPort }}</b></code
          ><ArrowRight :size="16" /><code
            >{{ c.host.includes(":") ? `[${c.host}]` : c.host }}:<b>{{
              c.remotePort
            }}</b></code
          >
        </div>
        <div class="actions">
          <span :class="{ live: status.running }">{{
            status.running
              ? "监听中"
              : status.elsewhere
                ? "其他会话运行中"
                : "已停止"
          }}</span><span>{{ status.connections }} 连接</span
          ><span v-if="c.restore">重连恢复</span><i />
          <template v-if="deleting === c.localPort"
            ><button @click="deleting = null">取消</button
            ><button
              class="danger"
              :disabled="busy || status.running || status.elsewhere"
              @click="remove(c.localPort)"
            >
              确认删除
            </button></template
          >
          <template v-else
            ><button
              :disabled="busy || !online || status.elsewhere"
              :class="{ start: !status.running }"
              @click="toggle({ config: c, ...status })"
            >
              {{ status.running ? "停止" : "启动" }}</button
            ><button
              :disabled="busy || status.running || status.elsewhere"
              @click="deleting = c.localPort"
            >
              删除
            </button></template
          >
        </div>
        <div v-if="status.error" role="alert">{{ status.error }}</div>
      </article>
    </div>
  </section>
</template>
<style scoped>
.tunnels {
  height: 100%;
  width: 100%;
  min-height: 0;
  overflow: auto;
  background: #0d1117;
  color: #dbe6f1;
  font:
    13px/1.55 "Microsoft YaHei UI",
    sans-serif;
  color-scheme: dark;
  container-type: inline-size;
  --line: #2b3746;
  --mint: #68e2bd;
  --muted: #9aafc3;
}
.tunnels * {
  box-sizing: border-box;
}
.inner {
  max-width: 1100px;
  margin: auto;
  padding: 18px;
}
.heading,
.summary,
.actions,
.route,
.check,
button {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}
.heading {
  color: var(--mint);
}
strong {
  font-size: 16px;
  color: #f2f7fb;
}
.heading button,
.check,
i {
  margin-left: auto;
}
.summary {
  gap: 18px;
  margin-top: 14px;
}
.hint,
.summary,
.actions,
.empty {
  color: var(--muted);
}
.live,
.start,
b {
  color: var(--mint);
}
.live:before {
  content: "";
  display: inline-block;
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: currentColor;
  margin-right: 6px;
}
form,
article,
.empty {
  border: 1px solid var(--line);
  background: #131b25;
  border-radius: 8px;
  padding: 14px;
  margin-top: 12px;
}
form {
  border-color: #40675f;
}
.fields {
  display: grid;
  grid-template-columns: 1fr 2fr 1fr;
  gap: 10px;
}
.fields label {
  min-width: 0;
}
.fields input,
button {
  border: 1px solid #374657;
  border-radius: 5px;
  color: inherit;
  background: #1d2835;
  font: inherit;
  padding: 6px 12px;
  min-height: 34px;
}
.fields input {
  display: block;
  width: 100%;
  background: #0d131b;
  margin-top: 6px;
  padding: 6px 8px;
  font-family: Consolas, monospace;
}
button {
  cursor: pointer;
  justify-content: center;
  gap: 5px;
}
.accent {
  background: var(--mint);
  color: #0b2420;
  border-color: transparent;
  font-weight: 600;
}
.danger,
[role="alert"] {
  color: #ffaba1;
}
button:disabled {
  opacity: 0.48;
  cursor: default;
}
button:enabled:hover {
  filter: brightness(1.18);
  border-color: #87afbe;
}
:focus-visible {
  outline: 2px solid #88caff;
  outline-offset: 2px;
}
.actions {
  margin-top: 12px;
  font-size: 12px;
  gap: 8px;
}
.check {
  margin: 0 auto 0 0;
  gap: 6px;
  color: #cddae7;
  cursor: pointer;
}
.check input {
  accent-color: var(--mint);
  margin: 0;
}
.route {
  color: #8098b0;
}
.route code {
  font:
    14px/1.6 Consolas,
    monospace;
  color: #dbe6f1;
  overflow-wrap: anywhere;
}
.empty {
  text-align: center;
  padding: 40px 12px;
  background: transparent;
  border-style: dashed;
}
[role="alert"] {
  margin-top: 10px;
  overflow-wrap: anywhere;
}
[role="alert"] button {
  display: inline-flex;
}
html[data-theme="light"] .tunnels {
  --line: inherit;
  --muted: inherit;
  --mint: var(--green);
  color-scheme: light;
  background: var(--canvas);
  color: var(--text);
}
html[data-theme="light"] .tunnels :is(strong, .check, .route code) {
  color: var(--text);
}
html[data-theme="light"] .tunnels :is(form, article) {
  background: var(--surface);
}
html[data-theme="light"] .tunnels form {
  border-color: var(--green);
}
html[data-theme="light"] .tunnels :is(.fields input, button) {
  border-color: var(--line);
  background: var(--raised);
}
html[data-theme="light"] .tunnels button:enabled:hover {
  filter: none;
  background: var(--hover);
  border-color: var(--blue);
}
html[data-theme="light"] .tunnels button.accent {
  background: var(--green);
  color: var(--on-accent);
  border-color: transparent;
}
html[data-theme="light"] .tunnels button.accent:enabled:hover {
  background: color-mix(in srgb, var(--green) 90%, black);
  border-color: transparent;
}
html[data-theme="light"] .tunnels :is(.danger, [role="alert"]) {
  color: var(--danger);
}
html[data-theme="light"] .tunnels :focus-visible {
  outline-color: var(--blue);
}
html[data-theme="light"] .tunnels .route,
html[data-theme="light"] .tunnels input::placeholder {
  color: var(--muted);
}
@container (max-width:520px) {
  .inner {
    padding: 12px;
  }
  .fields {
    grid-template-columns: 94px minmax(0, 1fr) 94px;
  }
  button {
    padding-inline: 9px;
  }
  .actions {
    gap: 6px;
  }
}
@container (min-width:780px) {
  article {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: center;
    gap: 8px;
  }
  article .actions {
    margin: 0;
  }
  article [role="alert"] {
    grid-column: 1/-1;
  }
}
</style>
