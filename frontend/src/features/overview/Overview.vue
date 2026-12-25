<script setup>
import { sessionCode } from "../terminal/sessionState.ts";
import { groupServers } from "../servers/groupServers.js";
import { computed, ref } from "vue";
import {
  ArrowLeftRight,
  Bell,
  ChevronRight,
  CircleAlert,
  CircleCheck,
  Clock3,
  DatabaseBackup,
  Folder,
  LayoutGrid,
  List,
  Network,
  Pencil,
  Plus,
  Server,
  SquareTerminal,
  Star,
  Unplug,
} from "lucide-vue-next";

const props = defineProps({
  servers: { type: Array, default: () => [] },
  tabs: { type: Array, default: () => [] },
  recent: { type: Array, default: () => [] },
  loaded: Boolean,
  error: String,
  lastSeen: { type: Object, default: () => ({}) },
  unread: { type: Number, default: 0 },
});
const emit = defineEmits(["connect", "add", "navigate", "select", "edit"]);
const filter = ref("全部");
const compact = ref(false);
const resources = [
  ["cpu", "CPU"],
  ["memory", "内存"],
  ["disk", "磁盘"],
];
const states = {
  online: "已连接",
  pending: "连接中",
  locked: "等待解锁",
  failed: "连接异常",
  offline: "未连接",
};
const priority = ["offline", "failed", "locked", "pending", "online"];
function status(state) {
  if (sessionCode(state) === "connected") return "online";
  if (sessionCode(state) === "connecting") return "pending";
  if (sessionCode(state) === "locked") return "locked";
  if (!state || sessionCode(state) === "disconnected") return "offline";
  return "failed";
}

import { activity } from "../../composables/activity.js";
const identity = (s) => JSON.stringify([s.ID, s.Host, s.Port, s.User]);
const sessions = computed(() => {
  const hosts = new Map();
  let tunnels = 0,
    transfers = 0;
  for (const tab of props.tabs) {
    if (tab.container || !tab.server) continue;
    const id = identity(tab.server);
    const kind = status(tab.state);
    if (kind === "online") {
      tunnels += tab.tunnelCount || 0;
      transfers += tab.transferCount || 0;
    }
    const prev = hosts.get(id);
    if (
      !prev ||
      priority.indexOf(kind) > priority.indexOf(prev.kind) ||
      (kind === "online" && !prev.tab.metrics && tab.metrics)
    ) {
      hosts.set(id, { tab, kind });
    }
  }
  return { hosts, tunnels, transfers };
});
const rows = computed(() =>
  props.servers.map((server) => {
    const { tab, kind = "offline" } =
      sessions.value.hosts.get(identity(server)) || {};
    const metrics = kind === "online" ? tab.metrics : null;
    const name = server.Name || server.Host || "未命名服务器";
    const group = server.Group?.trim() || "默认分组";
    const address = server.Host
      ? `${server.User ? server.User + "@" : ""}${server.Host}:${server.Port || 22}`
      : "未设置主机地址";
    const seen = formatTime(props.lastSeen[server.ID]);
    const updated = formatTime(metrics?.time);
    const detail =
      kind === "failed"
        ? tab.state
        : kind === "online"
          ? [metrics?.os, updated && `采样 ${updated}`]
              .filter(Boolean)
              .join(" · ") || "等待监控数据"
          : seen
            ? `上次连接 ${seen}`
            : "暂无连接记录";
    return { server, tab, kind, name, group, address, detail, metrics };
  }),
);
const favorites = computed(() => rows.value.filter((r) => r.server.Favorite));
const visible = computed(() => {
  if (filter.value === "收藏") return favorites.value;
  if (filter.value === "最近") {
    const index = new Map(rows.value.map((r) => [r.server.ID, r]));
    return [...new Set(props.recent)]
      .map((id) => index.get(id))
      .filter(Boolean);
  }
  return rows.value;
});
const grouped = computed(() => {
  if (filter.value === "最近") return [["", visible.value]];
  const index = new Map(visible.value.map((row) => [row.server.ID, row]));
  return groupServers(visible.value.map((row) => row.server)).map(
    ([name, items]) => [name, items.map((server) => index.get(server.ID))],
  );
});
const stats = computed(() => [
  ["服务器总数", rows.value.length, Server, "var(--blue)"],
  [
    "已连接",
    rows.value.filter((r) => r.kind === "online").length,
    CircleCheck,
    "var(--green)",
  ],
  [
    "异常",
    rows.value.filter((r) => r.kind === "failed").length,
    CircleAlert,
    "var(--danger)",
  ],
  ["收藏", favorites.value.length, Star, "var(--warning)"],
]);
function formatTime(value) {
  if (!value) return "";
  const date = new Date(value);
  if (Number.isNaN(date.getTime()))
    return typeof value === "string" ? value : "";
  return date.toLocaleString("zh-CN", {
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
  });
}
function percent(value) {
  return Number.isFinite(value)
    ? `${Math.round(Math.min(100, Math.max(0, value)))}%`
    : null;
}
</script>

<template>
  <div class="overview" aria-label="服务器总览">
    <div class="wrap">
      <div class="top">
        <h1>服务器总览</h1>
        <button
          title="备份与恢复"
          aria-label="备份与恢复"
          @click="emit('navigate', 'backup')"
        >
          <DatabaseBackup />
        </button>
        <button
          class="bell"
          :aria-label="`告警，${unread} 条未读`"
          title="告警中心"
          @click="emit('navigate', 'alerts')"
        >
          <Bell /><span v-if="unread > 0">{{
            unread > 99 ? "99+" : unread
          }}</span>
        </button>
        <button class="primary" @click="emit('add')"><Plus />添加服务器</button>
      </div>

      <div v-if="error" class="problem" role="alert">
        <CircleAlert />{{ error }}
      </div>
      <div v-if="!loaded && !error" class="message" role="status">
        正在读取服务器配置…
      </div>
      <template v-else-if="loaded || servers.length">
        <div class="summary">
          <div class="stats">
            <div
              v-for="[label, count, icon, color] in stats"
              :key="label"
              class="stat"
              :style="{ '--tone': color }"
            >
              <component :is="icon" aria-hidden="true" />
              <span>{{ label }}</span><strong>{{ count }}</strong>
            </div>
          </div>
          <div class="activity">
            <span
              ><Network />活动隧道 <b>{{ sessions.tunnels }}</b></span
            >
            <span
              ><ArrowLeftRight />传输任务 <b>{{ sessions.transfers }}</b></span
            >
            <button @click="emit('navigate', 'terminal')">
              <SquareTerminal />终端<ChevronRight />
            </button>
          </div>
        </div>

        <div v-if="!servers.length && !error" class="start">
          <div class="rack" aria-hidden="true">
            <div v-for="n in 3" :key="n"><span></span><span></span></div>
          </div>
          <div class="intro">
            <h2>添加第一台服务器</h2>
            <p>
              填写 SSH 地址和登录信息，保存后即可手动连接。连接后，这里会显示
              CPU、内存和磁盘使用率。
            </p>
            <div class="choices">
              <button class="primary" @click="emit('add')">
                <Plus />添加服务器
              </button>
              <button @click="emit('navigate', 'backup')">
                <DatabaseBackup />从备份恢复
              </button>
            </div>
          </div>
        </div>

        <template v-if="servers.length">
          <div class="toolbar">
            <div class="switch" role="group" aria-label="服务器范围">
              <button
                v-for="key in ['全部', '收藏', '最近']"
                :key="key"
                :aria-pressed="filter === key"
                @click="filter = key"
              >
                <Star v-if="key === '收藏'" /><Clock3 v-if="key === '最近'" />{{
                  key
                }}
              </button>
            </div>
            <div class="switch" role="group" aria-label="显示方式">
              <button
                title="卡片模式"
                aria-label="卡片模式"
                :aria-pressed="!compact"
                @click="compact = false"
              >
                <LayoutGrid />
              </button>
              <button
                title="列表模式"
                aria-label="列表模式"
                :aria-pressed="compact"
                @click="compact = true"
              >
                <List />
              </button>
            </div>
          </div>
          <div v-if="!visible.length" class="message">
            <Star v-if="filter === '收藏'" /><Clock3 v-else />
            {{
              filter === "收藏"
                ? "暂无收藏，可在服务器菜单中添加收藏"
                : "暂无最近连接，连接成功后会显示在这里"
            }}
            <button @click="filter = '全部'">查看全部</button>
          </div>
          <div v-else class="clusters">
            <section
              v-for="[name, items] in grouped"
              :key="name || 'recent'"
              class="cluster"
            >
              <header v-if="name" class="cluster-head">
                <Folder aria-hidden="true" />
                <strong :title="name">{{ name }}</strong>
                <small>{{ items.length }} 台</small>
              </header>
              <div class="machines" :class="{ compact }">
                <div
                  v-for="r in items"
                  :key="r.server.ID"
                  class="machine"
                  :class="r.kind"
                >
                  <div class="identity">
                    <div class="name">
                      <strong :title="r.name">{{ r.name }}</strong><span
                        class="group"
                        :title="r.group"
                        >{{ r.group }}</span
                      ><Star v-if="r.server.Favorite" aria-label="已收藏" />
                    </div>
                    <div class="address" :title="r.address">
                      {{ r.address }}
                    </div>
                  </div>
                  <span class="state" :title="r.tab?.state">{{
                    states[r.kind]
                  }}</span>
                  <div class="meters">
                    <div v-for="[key, label] in resources" :key="key">
                      <div class="reading">
                        {{ label }}
                        <b>{{ percent(r.metrics?.[key]) ?? "—" }}</b>
                      </div>
                      <div class="track">
                        <div
                          :style="{ width: percent(r.metrics?.[key]) || '0%' }"
                        ></div>
                      </div>
                    </div>
                  </div>
                  <div class="detail" :title="r.detail">{{ r.detail }}</div>
                  <div class="actions">
                    <button
                      :aria-label="`编辑 ${r.name}`"
                      title="编辑服务器"
                      @click="emit('edit', r.server)"
                    >
                      <Pencil />
                    </button>
                    <button
                      v-if="r.tab"
                      class="open"
                      @click="emit('select', r.tab.id)"
                    >
                      <SquareTerminal />{{
                        r.kind === "online" ? "终端" : "会话"
                      }}
                    </button>
                    <button
                      v-else
                      class="open"
                      @click="emit('connect', r.server)"
                    >
                      <Unplug />连接
                    </button>
                  </div>
                </div>
              </div>
            </section>
          </div>
        </template>
        <div v-if="activity.length" style="margin-top: 24px">
          <strong>近期操作 · 本次运行</strong>
          <div
            v-for="(a, i) in activity.slice(0, 6)"
            :key="i"
            style="
              padding: 8px 0;
              border-bottom: var(--edge);
              overflow-wrap: anywhere;
            "
          >
            <code>{{ a.time }}</code> {{ a.action }} {{ a.name }}
          </div>
        </div>
      </template>
    </div>
  </div>
</template>

<style scoped>
.overview {
  width: 100%;
  height: 100%;
  min-width: 0;
  min-height: 0;
  overflow: auto;
  container-type: inline-size;
  background: var(--canvas);
  color: var(--text);
  font-size: 13px;
  line-height: 1.5;
  font-variant-numeric: tabular-nums;
  --edge: 1px solid var(--line);
}
.wrap {
  padding: clamp(14px, 2.6cqi, 36px);
  max-width: 1480px;
  margin: auto;
}
.top,
.toolbar,
.activity,
.activity span,
.choices,
.switch,
.name,
.actions,
.problem,
.state {
  display: flex;
  align-items: center;
  gap: 8px;
}
h1,
h2 {
  margin: 0;
  font-size: clamp(20px, 2.2cqi, 26px);
  font-weight: 650;
}
h1 {
  margin-right: auto;
}
button {
  gap: 6px;
  min-height: 34px;
  padding: 7px 10px;
  color: var(--muted);
  border-radius: 7px;
}
button:hover {
  background: var(--hover);
  color: var(--text);
}
button:focus-visible {
  outline: 2px solid var(--blue);
  outline-offset: 2px;
}
.primary {
  background: var(--blue);
  color: var(--on-accent);
  font-weight: 600;
  padding-inline: 14px;
}
.primary:hover {
  color: var(--on-accent);
  background: color-mix(in srgb, var(--blue) 85%, var(--text));
}
.bell {
  position: relative;
  margin-right: 6px;
}
.bell span {
  position: absolute;
  top: -5px;
  right: -6px;
  padding: 0 5px;
  border-radius: 10px;
  background: var(--danger);
  color: var(--canvas);
  font:
    600 11px/17px "Segoe UI",
    sans-serif;
}
.problem {
  margin-top: 16px;
  color: var(--danger);
  overflow-wrap: anywhere;
  user-select: text;
}
.summary,
.machine,
.start,
.message {
  background: var(--surface);
  border: var(--edge);
  border-radius: 13px;
}
.summary,
.start,
.message {
  margin-top: 20px;
}
.stats {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  padding-block: 21px;
}
.stat {
  display: grid;
  grid-template-columns: auto 1fr;
  column-gap: 14px;
  align-items: center;
  padding-inline: 2.4cqi;
  color: var(--muted);
}
.stat + .stat {
  border-left: var(--edge);
}
.stat svg {
  grid-row: span 2;
  width: 40px;
  height: 40px;
  padding: 10px;
  border-radius: 12px;
  color: var(--tone);
  background: color-mix(in srgb, var(--tone) 11%, transparent);
}
.stat strong {
  font-size: 28px;
  line-height: 1.25;
  color: var(--text);
  font-weight: 600;
}
.activity {
  border-top: var(--edge);
  padding: 6px 2cqi;
  gap: 2.6cqi;
  color: var(--muted);
}
.activity b,
.reading b {
  color: var(--text);
  font-weight: 600;
}
.activity button {
  margin-left: auto;
  color: var(--blue);
}
.activity span:first-child svg {
  color: var(--cyan);
}
.activity span:nth-child(2) svg {
  color: var(--purple);
}
.start {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8cqi;
  padding: 64px 6cqi;
  background:
    radial-gradient(
      ellipse at 85% 55%,
      color-mix(in srgb, var(--blue) 10%, transparent),
      transparent 60%
    ),
    var(--surface);
}
.intro {
  max-width: 380px;
}
p {
  color: var(--muted);
  line-height: 1.9;
  margin: 10px 0 22px;
  font-size: 14px;
}
.choices {
  flex-wrap: wrap;
}
.rack {
  order: 1;
  position: relative;
  display: grid;
  gap: 6px;
  transform: skewY(-7deg);
  color: var(--blue);
}
.rack::before {
  content: "";
  position: absolute;
  inset: -40px -50px;
  background: radial-gradient(var(--muted) 1px, transparent 1px) center / 13px
    13px;
  opacity: 0.28;
  mask-image: radial-gradient(ellipse, black 25%, transparent 75%);
}
.rack div {
  position: relative;
  display: flex;
  align-items: center;
  gap: 6px;
  width: 128px;
  height: 34px;
  padding: 0 13px;
  background: var(--selected);
  border: 1px solid currentColor;
  border-radius: 7px;
  box-shadow: 7px 5px var(--raised);
}
.rack span {
  width: 5px;
  height: 5px;
  border-radius: 50%;
  background: currentColor;
}
.rack div::after {
  content: "";
  margin-left: auto;
  width: 36px;
  height: 10px;
  background: repeating-linear-gradient(
    90deg,
    currentColor 0 2px,
    transparent 2px 6px
  );
  opacity: 0.65;
}
.message {
  display: grid;
  justify-items: center;
  gap: 12px;
  padding: 48px 14px;
  color: var(--muted);
}
.message button {
  color: var(--blue);
}
.toolbar {
  justify-content: space-between;
  margin: 24px 0 14px;
}
.switch {
  padding: 3px;
  gap: 2px;
  border-radius: 10px;
  background: var(--surface);
  border: var(--edge);
}
.switch button {
  min-height: 30px;
  padding: 5px 11px;
}
.switch svg,
.actions svg {
  width: 15px;
  height: 15px;
}
.switch [aria-pressed="true"],
.open {
  background: var(--selected);
  color: var(--blue);
}
.clusters {
  display: grid;
  gap: 22px;
}
.cluster {
  padding: 0;
  border: 0;
}
.cluster-head {
  display: flex;
  align-items: center;
  gap: 8px;
  height: auto;
  margin-bottom: 10px;
  padding: 0;
  min-width: 0;
  font: inherit;
  color: var(--muted);
  background: transparent;
  border: 0;
}
.cluster-head svg {
  width: 15px;
  height: 15px;
  flex: none;
}
.cluster-head strong {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--text);
  font-size: 14px;
  font-weight: 650;
}
.cluster-head small {
  flex: none;
  font-size: 12px;
}
.machines {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 310px), 1fr));
  gap: 14px;
}
.machine {
  --signal: var(--muted);
  display: grid;
  min-width: 0;
  align-items: center;
  padding: 18px;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 16px 10px;
  grid-template-areas: "host state" "meters meters" "detail actions";
}
.machine:hover,
.machine:focus-within {
  border-color: color-mix(in srgb, var(--blue) 48%, var(--line));
}
.online {
  --signal: var(--green);
}
.failed {
  --signal: var(--danger);
}
.pending,
.locked {
  --signal: var(--warning);
}
.identity {
  grid-area: host;
  min-width: 0;
}
.name {
  font-size: 15px;
  min-width: 0;
}
.name svg {
  width: 14px;
  height: 14px;
  flex: none;
  fill: var(--warning);
  color: var(--warning);
}
.name strong,
.address,
.detail,
.group {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.name strong {
  min-width: 0;
}
.group {
  flex: none;
  max-width: 46%;
  padding: 1px 7px;
  border-radius: 999px;
  background: var(--raised);
  color: var(--muted);
  font-size: 11px;
  font-weight: 500;
  line-height: 18px;
}
.address,
.detail,
.reading {
  color: var(--muted);
  font-size: 12px;
}
.address {
  margin-top: 4px;
  font-family: Consolas, monospace;
  user-select: text;
}
.state {
  grid-area: state;
  justify-self: end;
  color: var(--signal);
  font-size: 12px;
  gap: 6px;
}
.state::before {
  content: "";
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: currentColor;
}
.meters {
  grid-area: meters;
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 15px;
}
.reading {
  display: flex;
  justify-content: space-between;
}
.track {
  margin-top: 6px;
  height: 4px;
  background: var(--raised);
  border-radius: 4px;
  overflow: hidden;
}
.track div {
  height: 100%;
  background: var(--blue);
}
.meters > div:nth-child(2) .track div {
  background: var(--cyan);
}
.meters > div:last-child .track div {
  background: var(--purple);
}
.detail {
  grid-area: detail;
}
.failed .detail {
  color: var(--danger);
  user-select: text;
}
.actions {
  grid-area: actions;
  justify-self: end;
  gap: 4px;
}
.actions button {
  min-height: 30px;
  padding: 6px 9px;
}
.compact {
  grid-template-columns: 1fr;
  gap: 6px;
}
.compact .machine {
  padding: 12px 16px;
  border-radius: 9px;
  gap: 5px 18px;
  grid-template-columns: minmax(0, 1fr) auto minmax(230px, 1fr) auto;
  grid-template-areas: "host state meters actions" "detail detail meters actions";
}
@container (max-width: 720px) {
  .stat {
    grid-template-columns: 1fr;
    justify-items: center;
    gap: 6px;
    font-size: 12px;
  }
  .stat svg {
    grid-row: auto;
    width: 20px;
    height: 20px;
    padding: 0;
    background: none;
  }
  .stat strong {
    font-size: 23px;
  }
  .start {
    flex-direction: column;
    text-align: center;
    gap: 26px;
    padding-block: 32px;
  }
  .rack {
    order: 0;
    transform: scale(0.8) skewY(-7deg);
  }
  .choices {
    justify-content: center;
  }
  .compact .machine {
    grid-template-columns: minmax(0, 1fr) auto auto;
    grid-template-areas: "host state actions" "detail detail detail" "meters meters meters";
    gap: 7px 12px;
  }
  .compact .track {
    display: none;
  }
  .compact .reading {
    justify-content: start;
    gap: 8px;
  }
}
@container (max-width: 520px) {
  .top,
  .activity span {
    gap: 5px;
  }
  .activity {
    font-size: 12px;
  }
  .top button,
  .activity button,
  .switch button {
    padding-inline: 8px;
  }
  .activity button svg:last-child {
    display: none;
  }
  .toolbar {
    margin-top: 16px;
  }
  .stats {
    padding-block: 14px;
  }
}
@media (prefers-reduced-motion: reduce) {
  button {
    transition: none;
  }
}
</style>
