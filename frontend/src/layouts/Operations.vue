<script setup>
import {
  sessionCode,
  isInterrupted,
} from "../features/terminal/sessionState.ts";

import { defineAsyncComponent, inject, ref, watch } from "vue";
import { labels, hostPages } from "./navigation.js";
import Overview from "../features/overview/Overview.vue";
const OperationsCenter = defineAsyncComponent(
  () => import("../features/automation/OperationsCenter.vue"),
);
const Alerts = defineAsyncComponent(
  () => import("../features/alerts/Alerts.vue"),
);
const tools = {
  dashboard: defineAsyncComponent(
    () => import("../features/monitoring/Dashboard.vue"),
  ),
  processes: defineAsyncComponent(
    () => import("../features/processes/Processes.vue"),
  ),
  services: defineAsyncComponent(
    () => import("../features/services/Services.vue"),
  ),
  ports: defineAsyncComponent(() => import("../features/processes/Ports.vue")),
};
const pid = ref();
function process(value) {
  pid.value = value;
  emit("navigate", "processes");
}
function tunnel(port, host) {
  if (!props.host) return;
  props.host.preset = {
    port,
    host:
      !host || ["*", "0.0.0.0"].includes(host)
        ? "127.0.0.1"
        : host === "::"
          ? "::1"
          : host,
  };
  emit("navigate", "tunnels");
}
import { ArrowLeft, Server, PlugZap, X } from "lucide-vue-next";
const Docker = defineAsyncComponent(
  () => import("../features/docker/Docker.vue"),
);
const Logs = defineAsyncComponent(() => import("../features/logs/Logs.vue"));
const Tunnels = defineAsyncComponent(
  () => import("../features/tunnels/Tunnels.vue"),
);
const Backup = defineAsyncComponent(
  () => import("../features/backup/Backup.vue"),
);
const Team = defineAsyncComponent(
  () => import("../features/team/Team.vue"),
);
const props = defineProps([
  "mode",
  "host",
  "tabs",
  "servers",
  "commands",
  "loaded",
  "recent",
  "lastSeen",
  "error",
  "unread",
]);
const emit = defineEmits([
  "navigate",
  "shell",
  "restored",
  "quick",
  "add",
  "connect",
  "edit",
  "select",
]);
const { feedback } = inject("workspace");
const maxLogs = 8;
watch(
  () => props.mode,
  (mode) => {
    if (mode !== "processes") pid.value = undefined;
  },
);
function logs(tab, container, name) {
  if (!tab) return;
  const list = tab.logTargets || [];
  const existing = list.find((item) => item.container === container);
  if (existing) {
    existing.name = name;
    tab.logTarget = existing;
  } else if (list.length >= maxLogs) {
    feedback.value.show("无法再打开日志", "最多同时打开 8 路日志");
    return;
  } else {
    const item = { container, name };
    tab.logTargets = [...list, item];
    tab.logTarget = item;
  }
  emit("navigate", "logs");
}
function closeLog(tab, item) {
  const list = (tab.logTargets || []).filter(
    (entry) => entry.container !== item.container,
  );
  tab.logTargets = list;
  if (tab.logTarget?.container === item.container)
    tab.logTarget = list[list.length - 1];
}
</script>
<template>
  <div v-show="mode !== 'terminal'" class="ops">
    <div class="pathbar" v-if="mode !== 'overview'">
      <button title="返回终端" @click="emit('navigate', 'terminal')">
        <ArrowLeft /></button
      ><strong>{{ labels[mode] }}</strong
      ><template v-if="hostPages.has(mode) && host"
        ><Server /><code
          >{{ host.server.Name }} · {{ host.server.User }}@{{
            host.server.Host
          }}</code
        ></template
      >
    </div>
    <div class="surface" v-if="mode === 'overview'">
      <Overview
        :servers="servers"
        :tabs="tabs"
        :recent="recent"
        :loaded="loaded"
        :error="error"
        :last-seen="lastSeen"
        :unread="unread"
        @connect="emit('connect', $event)"
        @select="emit('select', $event)"
        @navigate="emit('navigate', $event)"
        @add="emit('add')"
        @edit="emit('edit', $event)"
      />
    </div>
    <div class="surface" v-else-if="mode === 'automation'">
      <OperationsCenter :tabs="tabs" :servers="servers" :active="true" />
    </div>
    <div class="surface" v-else-if="mode === 'alerts'">
      <Alerts :servers="servers" :active="true" />
    </div>
    <div class="surface" v-else-if="mode === 'backup' && loaded">
      <Backup
        :servers="servers"
        :commands="commands"
        @restored="(s, c) => emit('restored', s, c)"
      />
    </div>
    <div class="empty-ops" v-else-if="mode === 'backup'">
      配置尚未载入，请检查服务器列表。
    </div>
    <div class="surface" v-else-if="mode === 'team' && loaded">
      <Team
        :servers="servers"
        @restored="(s) => emit('restored', s, commands)"
      />
    </div>
    <div class="empty-ops" v-else-if="mode === 'team'">
      配置尚未载入，请检查服务器列表。
    </div>
    <div
      class="empty-ops"
      v-else-if="!host || sessionCode(host.state) !== 'connected'"
    >
      <PlugZap /><strong>需要先连接服务器</strong>
      <p>{{ labels[mode] }}使用当前主机的 SSH 连接</p>
      <button
        class="primary"
        @click="servers.length ? emit('quick') : emit('add')"
        :disabled="!loaded"
      >
        {{ servers.length ? "选择服务器" : "添加服务器" }}
      </button>
    </div>
    <div class="surface" v-else-if="tools[mode]">
      <component
        :is="tools[mode]"
        :key="host.id"
        :id="host.id"
        :server="host.server"
        :active="true"
        :pid="mode === 'processes' ? pid : undefined"
        @process="process"
        @tunnel="tunnel"
      />
    </div>
    <template v-for="t in tabs" :key="t.id"
      ><template v-if="!t.container && sessionCode(t.state) === 'connected'">
        <div
          v-if="t.dockerOpened"
          v-show="mode === 'docker' && host === t"
          class="surface"
        >
          <Docker
            :id="t.id"
            :server="t.server"
            :active="mode === 'docker' && host === t"
            @logs="(container, name) => logs(t, container, name)"
            @shell="(id, name) => emit('shell', id, name)"
          />
        </div>
        <div
          v-if="t.logsOpened"
          v-show="mode === 'logs' && host === t"
          class="surface logs-surface"
        >
          <div v-if="(t.logTargets || []).length" class="log-tabs">
            <button
              v-for="item in t.logTargets"
              :key="item.container"
              :class="{ on: t.logTarget?.container === item.container }"
              :title="item.container"
              @click="t.logTarget = item"
            >
              <span>{{ item.name || item.container }}</span>
              <i title="关闭日志" @click.stop="closeLog(t, item)"><X /></i>
            </button>
            <button class="add-log" @click="emit('navigate', 'docker')">
              添加容器
            </button>
          </div>
          <Logs
            v-if="!(t.logTargets || []).length"
            :id="t.id"
            container=""
            name=""
            :active="mode === 'logs' && host === t"
            @choose="emit('navigate', 'docker')"
          />
          <Logs
            v-for="item in t.logTargets || []"
            v-show="t.logTarget?.container === item.container"
            :key="item.container"
            :id="t.id"
            :container="item.container"
            :name="item.name"
            :active="mode === 'logs' && host === t"
            @choose="emit('navigate', 'docker')"
          />
        </div>
        <div
          v-if="t.tunnelsOpened"
          v-show="mode === 'tunnels' && host === t"
          class="surface"
        >
          <Tunnels
            :preset="t.preset"
            :id="t.id"
            :server="t.server"
            :active="mode === 'tunnels' && host === t"
            @count="(n) => (t.tunnelCount = n)"
          />
        </div> </template
    ></template>
  </div>
</template>
<style scoped>
.ops {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
  min-width: 0;
  background: var(--canvas);
  color: var(--text);
}
.pathbar {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 8px 14px;
  border-bottom: 1px solid var(--line);
  min-height: 50px;
}
.pathbar strong {
  white-space: nowrap;
}
.pathbar > svg {
  margin-left: auto;
  color: var(--green);
}
.pathbar code {
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  color: var(--muted);
}
.surface {
  flex: 1;
  min-height: 0;
  overflow: auto;
  min-width: 0;
}
.logs-surface {
  display: flex;
  flex-direction: column;
  overflow: hidden;
}
.log-tabs {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 8px 12px 0;
  overflow: auto;
  flex: none;
}
.log-tabs button {
  display: flex;
  align-items: center;
  gap: 6px;
  max-width: 220px;
  padding: 6px 8px;
  border: 1px solid var(--line);
  border-radius: 8px 8px 0 0;
  background: var(--panel);
  color: var(--muted);
}
.log-tabs button.on {
  color: var(--text);
  border-bottom-color: transparent;
  background: var(--canvas);
}
.log-tabs span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.log-tabs i {
  display: grid;
  place-items: center;
  width: 16px;
  height: 16px;
  border-radius: 4px;
}
.log-tabs i:hover {
  background: var(--line);
  color: var(--text);
}
.log-tabs svg {
  width: 12px;
  height: 12px;
}
.log-tabs .add-log {
  color: var(--blue);
}
.logs-surface :deep(.logs) {
  flex: 1;
  min-height: 0;
}
.empty-ops {
  margin: auto;
  display: grid;
  justify-items: center;
  gap: 15px;
  color: var(--muted);
}
.empty-ops strong {
  font-size: 19px;
  color: var(--text);
}
.empty-ops svg {
  width: 42px;
  height: 42px;
  color: var(--blue);
}
</style>
