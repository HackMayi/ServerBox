<script setup>
import { computed, ref, watch } from "vue";
import {
  BellRing,
  CheckCheck,
  Inbox,
  SlidersHorizontal,
  VolumeX,
} from "lucide-vue-next";
import { alerts, alertRule, checks, metrics } from "./alerts.js";

const props = defineProps({
  servers: { type: Array, default: () => [] },
  active: Boolean,
});
const { rules, history, unread, status, warning, desktopError } = alerts;
const id = ref(""),
  draft = ref(alertRule()),
  messages = ref(unread.value > 0),
  filter = ref(""),
  onlyUnread = ref(false),
  confirming = ref(false);
const now = ref(Date.now());
const format = (time) =>
  new Date(time).toLocaleString("zh-CN", { hour12: false });
watch(
  () => props.servers.map((s) => s.ID),
  (ids) => {
    if (!ids.includes(id.value)) id.value = ids[0] || "";
  },
  { immediate: true },
);
watch(
  id,
  () => {
    draft.value = alertRule(rules.value.get(id.value));
  },
  { immediate: true },
);
watch(
  () => props.active,
  (active, _, cleanup) => {
    confirming.value = false;
    if (!active) return;
    now.value = Date.now();
    const timer = setInterval(() => {
      now.value = Date.now();
    }, 10000);
    cleanup(() => clearInterval(timer));
  },
  { immediate: true },
);
const visible = computed(() =>
  history.value.filter(
    (e) =>
      (!onlyUnread.value || !e.read) &&
      (!filter.value || filter.value === e.id),
  ),
);
const sources = computed(
  () => new Map(history.value.map((e) => [e.id, e.name])),
);
const dirty = computed(
  () =>
    JSON.stringify(draft.value) !==
    JSON.stringify(alertRule(rules.value.get(id.value))),
);
function save() {
  alerts.configure(id.value, draft.value);
  draft.value = alertRule(rules.value.get(id.value));
}
function mute(minutes) {
  now.value = Date.now();
  draft.value.until = minutes ? now.value + minutes * 60000 : 0;
  alerts.configure(id.value, {
    ...rules.value.get(id.value),
    until: draft.value.until,
  });
}
</script>

<template>
  <div class="alerts">
    <div class="wrap">
      <div class="bar">
        <h2><BellRing :size="20" />告警中心</h2>
        <div class="switch">
          <button
            :aria-pressed="!messages"
            @click="
              messages = false;
              confirming = false;
            "
          >
            <SlidersHorizontal :size="15" />规则
          </button>
          <button :aria-pressed="messages" @click="messages = true">
            <Inbox :size="15" />消息 <b v-if="unread">{{ unread }}</b>
          </button>
        </div>
      </div>
      <p v-if="warning || desktopError" class="warn" role="alert">
        {{ warning || desktopError }}
      </p>
      <template v-if="!messages">
        <div v-if="!servers.length" class="blank">
          添加服务器后即可设置告警规则
        </div>
        <form v-else @submit.prevent="save">
          <div class="bar">
            <select v-model="id" aria-label="选择服务器" class="source">
              <option v-for="s in servers" :key="s.ID" :value="s.ID">
                {{ s.Name }}{{ rules.get(s.ID)?.enabled ? " · 已启用" : "" }}
              </option>
            </select>
            <label
              ><input type="checkbox" v-model="draft.enabled" />启用告警</label
            >
            <button class="save" :disabled="!dirty">
              {{ dirty ? "保存规则" : "已保存" }}
            </button>
          </div>
          <small v-if="dirty">切换服务器前请保存本次更改</small>
          <div class="columns">
            <div class="panel">
              <h4>资源用量</h4>
              <small>达到阈值并持续指定时间后提醒，填 0 关闭该项。</small>
              <label v-for="(name, k) in metrics" :key="k" class="field">
                {{ name
                }}<input
                  type="number"
                  min="0"
                  max="100"
                  required
                  v-model.number="draft[k]"
                />%
              </label>
              <label class="field"
                >持续时间<input
                  type="number"
                  min="0"
                  max="3600"
                  required
                  v-model.number="draft.seconds"
                />秒</label
              >
              <label class="field"
                >同类告警冷却<input
                  type="number"
                  min="0"
                  max="1440"
                  required
                  v-model.number="draft.cooldown"
                />分钟</label
              >
              <small>持续异常只提醒一次，恢复后再次触发受冷却限制。</small>
            </div>
            <div class="panel">
              <h4>会话与服务</h4>
              <label
                ><input type="checkbox" v-model="draft.ssh" />SSH
                意外断线</label
              >
              <template v-for="(name, k) in checks" :key="k">
                <label
                  ><input type="checkbox" v-model="draft[k]" />{{ name }}</label
                >
                <small class="warn" v-if="status.has(`${id}/${k}`)">{{
                  status.get(`${id}/${k}`)
                }}</small>
              </template>
              <small
                >仅使用已连接的主机会话，每 2 分钟只读检查一次。每项最多 50
                条，Docker 只报非零退出码。</small
              >
              <h4>通知方式</h4>
              <label
                ><input
                  type="checkbox"
                  v-model="draft.recovery"
                />异常恢复时提醒</label
              >
              <label
                ><input type="checkbox" v-model="draft.desktop" />同时发送
                Windows 桌面提醒</label
              >
              <small>系统通知可能在锁屏显示服务器名称和异常摘要。</small>
            </div>
          </div>
          <div class="panel bar">
            <div>
              <h4><VolumeX :size="16" />临时静音</h4>
              <small>{{
                draft.until > now
                  ? `静音至 ${format(draft.until)}`
                  : "立即生效，静音期间仅记录消息"
              }}</small>
            </div>
            <button type="button" v-if="draft.until > now" @click="mute(0)">
              取消静音
            </button>
            <template v-else
              ><button
                type="button"
                v-for="m in [15, 60, 480]"
                :key="m"
                @click="mute(m)"
              >
                {{ m < 60 ? "15 分钟" : `${m / 60} 小时` }}
              </button></template
            >
          </div>
        </form>
      </template>
      <template v-else>
        <div class="bar">
          <select v-model="filter" aria-label="筛选消息来源" class="source">
            <option value="">全部服务器</option>
            <option
              v-for="[value, name] in sources"
              :key="value"
              :value="value"
            >
              {{ name }}
            </option>
          </select>
          <label><input type="checkbox" v-model="onlyUnread" />仅未读</label>
          <button :disabled="!unread" @click="alerts.mark()">
            <CheckCheck :size="16" />全部已读
          </button>
          <button :disabled="!history.length" @click="confirming = true">
            清空
          </button>
        </div>
        <div v-if="confirming" class="panel bar" role="alert">
          清空所有服务器的历史消息？<button @click="confirming = false">
            取消</button
          ><button
            class="warn"
            @click="
              alerts.clear();
              filter = '';
              confirming = false;
            "
          >
            确认清空
          </button>
        </div>
        <p><small>本机保留最近 300 条消息 · 点击单条标为已读</small></p>
        <div v-if="!visible.length" class="blank">
          {{ history.length ? "没有符合条件的消息" : "暂无告警记录" }}
        </div>
        <button
          class="entry"
          v-for="(e, i) in visible"
          :key="i"
          @click="alerts.mark(e)"
        >
          <span :class="e.recovered ? 'good' : 'warn'">{{
            e.recovered ? "恢复" : "告警"
          }}</span>
          <span
            ><strong>{{ e.name }}</strong> {{ e.text
            }}<small
              >{{ format(e.time) }} {{ e.muted ? " · 已静音" : "" }}</small
            ></span
          >
          <b v-if="!e.read">未读</b>
        </button>
      </template>
    </div>
  </div>
</template>

<style scoped>
.alerts {
  height: 100%;
  width: 100%;
  overflow: auto;
  background: var(--canvas);
  color: var(--text);
  container-type: inline-size;
  font-size: 14px;
  font-variant-numeric: tabular-nums;
}
.wrap {
  max-width: 1100px;
  margin: auto;
  padding: clamp(14px, 3cqw, 32px);
}
.bar,
.switch,
h2,
h4,
label,
button {
  display: flex;
  align-items: center;
  gap: 9px;
}
.bar {
  flex-wrap: wrap;
  margin-bottom: 14px;
}
h2,
h4 {
  margin: 0;
  font-size: 15px;
}
h2 {
  font-size: 19px;
  margin-right: auto;
}
h2 svg,
.switch [aria-pressed="true"] {
  color: var(--blue);
}
.switch {
  padding: 3px;
  background: var(--surface);
  border: var(--border);
  border-radius: 9px;
  gap: 2px;
}
.switch [aria-pressed="true"],
b {
  background: var(--selected);
}
b {
  color: var(--blue);
  font-size: 12px;
  padding: 2px 6px;
  border-radius: 8px;
  white-space: nowrap;
}
button {
  min-height: 35px;
  padding: 7px 11px;
  background: var(--raised);
}
.switch button {
  background: transparent;
}
button:enabled:hover {
  background: var(--hover);
}
button.save:enabled {
  background: var(--blue);
  color: var(--on-accent);
}
.source {
  flex: 1;
  min-width: 130px;
  width: 0;
  text-overflow: ellipsis;
}
.columns {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 14px;
  margin: 14px 0;
}
.panel,
.entry {
  background: var(--surface);
  border: var(--border);
  border-radius: 10px;
  padding: 17px;
  min-width: 0;
}
.panel.bar div {
  margin-right: auto;
}
.panel h4:not(:first-child) {
  border-top: var(--border);
  padding-top: 15px;
  margin-top: 15px;
}
small {
  display: block;
  line-height: 1.65;
  margin-top: 5px;
  color: var(--muted);
}
form {
  display: block;
}
label {
  min-height: 36px;
  cursor: pointer;
  color: var(--text);
}
form small {
  font-size: 12px;
}
.alerts input[type="checkbox"] {
  width: 16px;
  height: 16px;
  margin: 0;
  accent-color: var(--blue);
}
.field {
  display: grid;
  grid-template-columns: 1fr 88px 32px;
  margin: 12px 0;
}
.field input {
  text-align: right;
}
.entry {
  width: 100%;
  white-space: normal;
  text-align: left;
  margin: 7px 0;
  gap: 14px;
  align-items: baseline;
}
.entry span:nth-child(2) {
  flex: 1;
  overflow-wrap: anywhere;
}
.entry strong {
  margin-right: 7px;
}
.warn {
  color: var(--danger);
}
.good {
  color: var(--green);
}
.blank {
  color: var(--muted);
  text-align: center;
  padding: 14% 0;
  border: 1px dashed var(--line);
  border-radius: 10px;
}
@container (max-width:720px) {
  .columns {
    grid-template-columns: 1fr;
  }
  .panel {
    padding: 14px;
  }
}
</style>
