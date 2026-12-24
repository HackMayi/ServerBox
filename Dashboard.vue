<script setup>
import { computed, ref } from "vue";
import {
  Activity,
  Cpu,
  HardDrive,
  MemoryStick,
  ArrowDownUp,
} from "lucide-vue-next";
import {
  metricsFor,
  historyFor,
  setIntervalSeconds,
  intervals,
  chartPath,
  pct,
  bytes,
  speed,
} from "./metrics.js";

const props = defineProps({
  id: String,
  server: Object,
  active: { type: Boolean, default: true },
});
const job = computed(() => metricsFor(props.id));
const data = computed(() => job.value?.current);
const raw = computed(() => data.value?.raw || {});
const ranges = [
  [5, "5 分"],
  [30, "30 分"],
  [60, "1 小时"],
  [1440, "24 小时"],
];
const range = ref(5);
const span = computed(() => range.value * 60000);
const points = computed(() =>
  props.active ? historyFor(job.value, span.value) : [],
);
const clock = (time) => new Date(time).toTimeString().slice(0, 8);
const number = (n) => (n == null ? "—" : String(n));
const duration = computed(() => {
  const n = raw.value.uptime;
  if (n == null) return "—";
  return `${Math.floor(n / 86400)} 天 ${Math.floor(n / 3600) % 24} 时 ${Math.floor(n / 60) % 60} 分`;
});
function capacity(used, total) {
  return used == null || !total
    ? "—"
    : `${bytes(used * 1024)} / ${bytes(total * 1024)}`;
}
const cards = computed(() => [
  [
    "CPU",
    Cpu,
    data.value?.cpu,
    data.value?.cores.length
      ? `${data.value.cores.length} 个逻辑核心`
      : "核心数未知",
    "blue",
  ],
  [
    "内存",
    MemoryStick,
    data.value?.memory,
    capacity(data.value?.used, raw.value.MemTotal),
    "cyan",
  ],
  [
    "交换空间",
    ArrowDownUp,
    data.value?.swap,
    raw.value.SwapTotal === 0
      ? "未启用"
      : capacity(data.value?.swapUsed, raw.value.SwapTotal),
    "warning",
  ],
  [
    "根分区 /",
    HardDrive,
    data.value?.disk,
    capacity(...(raw.value.disk || [])),
    "purple",
  ],
]);
const definitions = [
  [
    "资源使用率",
    pct,
    [
      ["cpu", "CPU", "blue"],
      ["memory", "内存", "cyan"],
      ["swap", "交换", "warning"],
      ["disk", "磁盘", "purple"],
    ],
  ],
  [
    "网络流量",
    speed,
    [
      ["rx", "接收", "blue"],
      ["tx", "发送", "cyan"],
    ],
  ],
  [
    "磁盘 I/O",
    speed,
    [
      ["read", "读取", "purple"],
      ["write", "写入", "warning"],
    ],
  ],
  ["TCP 连接", number, [["tcp", "当前建立", "green"]]],
  ["系统负载", number, [["load1", "1 分钟", "blue"]]],
];
const charts = computed(() =>
  definitions.map(([title, format, series]) => {
    const peak =
      format === pct
        ? 100
        : Math.max(
            1,
            ...series.map(([k]) => Math.max(...points.value.map((p) => p[k]))),
          );
    const lines = series.map(([key, label, color]) => ({
      key,
      label,
      color: `var(--${color})`,
      path: chartPath(points.value, key, job.value?.time, span.value, peak),
    }));
    return {
      title,
      format,
      lines,
      peak: format(peak),
      empty: lines.every((line) => !line.path),
    };
  }),
);
const cursor = ref(null);
function inspect(event) {
  const rect = event.currentTarget.getBoundingClientRect();
  cursor.value = Math.min(
    1,
    Math.max(0, (event.clientX - rect.left) / rect.width),
  );
}
const focus = computed(() => {
  if (cursor.value === null || !points.value.length) return null;
  const target = job.value.time - (1 - cursor.value) * span.value;
  return points.value.reduce((best, p) =>
    Math.abs(p.time - target) < Math.abs(best.time - target) ? p : best,
  );
});
</script>
<template>
  <div v-if="active" class="dashboard">
    <div class="content">
      <div class="toolbar">
        <div class="identity">
          <Activity /><strong>{{
            server?.Name || raw.host || "Linux 监控"
          }}</strong>
        </div>
        <label
          >采样间隔
          <select
            :disabled="!job"
            :value="job?.interval ?? 5"
            @change="setIntervalSeconds(id, Number($event.target.value))"
          >
            <option v-for="n in intervals" :key="n" :value="n">
              {{ n }} 秒
            </option>
          </select></label
        >
      </div>
      <div class="status" :class="{ error: job?.error }" role="status">
        {{
          !job
            ? "连接 Linux 主机后开始采集"
            : job.error ||
              (data
                ? `更新于 ${clock(data.time)} · ${data.os || "Linux"} · 已运行 ${duration}`
                : "正在读取系统信息…")
        }}
      </div>
      <template v-if="job">
        <div class="cards">
          <div
            v-for="[title, icon, value, detail, color] in cards"
            :key="title"
            class="panel stat"
            :style="{ '--accent': `var(--${color})` }"
          >
            <div class="label"><component :is="icon" />{{ title }}</div>
            <strong>{{ pct(value) }}</strong>
            <div class="bar">
              <div :style="{ width: (value ?? 0) + '%' }" />
            </div>
            <small>{{ detail }}</small>
          </div>
        </div>
        <div class="panel info">
          <div>
            主机名 <b>{{ raw.host || "—" }}</b>
          </div>
          <div>
            内核与架构 <b>{{ raw.kernel || "—" }}</b>
          </div>
          <div>
            负载 · 1 / 5 / 15 分钟 <b>{{ raw.load?.join(" / ") || "—" }}</b>
          </div>
          <div>
            TCP · 当前建立 / 等待关闭
            <b>{{ number(raw.tcp) }} / {{ number(raw.tw) }}</b>
          </div>
          <div class="full">
            处理器 <b>{{ raw.model || "—" }}</b>
          </div>
          <div>
            服务器时间 <b>{{ raw.clock || "—" }}</b>
          </div>
          <div>
            登录用户 <b>{{ raw.account || server?.User || "—" }}</b>
          </div>
          <div class="full">
            网络接口
            <b style="overflow-wrap: anywhere">{{ raw.addresses || "—" }}</b>
          </div>
          <div v-if="data?.cores.length" class="cores full">
            <div
              v-for="[core, p] in data.cores"
              :key="core"
              :title="`CPU ${core} · ${pct(p)}`"
            >
              <span>#{{ core }}</span> {{ pct(p) }}
              <div class="bar"><div :style="{ width: (p ?? 0) + '%' }" /></div>
            </div>
          </div>
        </div>
        <div class="toolbar history">
          <strong>连接期间趋势</strong>
          <div class="ranges" role="group" aria-label="历史范围">
            <button
              v-for="[n, label] in ranges"
              :key="n"
              type="button"
              :aria-pressed="range === n"
              @click="
                range = n;
                cursor = null;
              "
            >
              {{ label }}
            </button>
          </div>
        </div>
        <div class="charts">
          <div v-for="chart in charts" :key="chart.title" class="panel plot">
            <div class="toolbar">
              <strong>{{ chart.title }}</strong><small>{{
                focus ? clock(focus.time) : "当前"
              }}</small>
            </div>
            <div class="legend">
              <span
                v-for="line in chart.lines"
                :key="line.key"
                :style="{ color: line.color }"
                >{{ line.label }}
                {{ chart.format((focus || data)?.[line.key]) }}</span
              >
            </div>
            <small>{{ chart.peak }}</small>
            <div
              class="graph"
              @pointermove="inspect"
              @pointerleave="cursor = null"
            >
              <svg
                viewBox="0 0 400 100"
                preserveAspectRatio="none"
                fill="none"
                role="img"
                :aria-label="chart.title + '历史曲线'"
              >
                <path
                  v-for="(line, index) in chart.lines"
                  :key="line.key"
                  :d="line.path"
                  :stroke="line.color"
                  :stroke-dasharray="index % 2 ? '5 3' : undefined"
                  vector-effect="non-scaling-stroke"
                  stroke-linecap="round"
                />
              </svg>
              <span v-if="chart.empty">{{ job.error || "暂无有效样本" }}</span>
              <div
                v-else-if="focus"
                class="cursor"
                :style="{
                  left: (1 - (job.time - focus.time) / span) * 100 + '%',
                }"
              />
            </div>
            <div class="toolbar axis">
              <small>{{ clock(job.time - span) }}</small><small>{{
                clock(job.time)
              }}</small>
            </div>
          </div>
        </div>
        <small
          >仅记录连接期间的数据，断开处留空。24 小时视图按分钟汇总，速率与 CPU
          用量需连续两次采样。</small
        >
      </template>
    </div>
  </div>
</template>
<style scoped>
.dashboard {
  width: 100%;
  height: 100%;
  min-height: 0;
  min-width: 0;
  overflow: auto;
  container-type: inline-size;
  background: var(--canvas);
  color: var(--text);
  font-variant-numeric: tabular-nums;
  --accent: var(--blue);
}
.content {
  padding: clamp(12px, 2.4cqw, 24px);
  max-width: 1100px;
  margin: auto;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 12px;
  overflow-wrap: anywhere;
}
.toolbar,
.identity,
.label,
.legend,
.ranges,
label {
  display: flex;
  align-items: center;
  gap: 8px;
}
.toolbar {
  justify-content: space-between;
  flex-wrap: wrap;
}
.identity {
  font-size: 18px;
  min-width: 0;
  flex: 1;
}
.identity svg,
.label svg {
  color: var(--accent);
}
.status,
.dashboard small,
.dashboard label,
.info,
.label {
  font-size: 12px;
  color: var(--muted);
}
.status.error {
  color: var(--warning);
}
.dashboard select,
.ranges {
  border: var(--border);
  border-radius: 7px;
  background: var(--surface);
  padding: 3px;
  gap: 2px;
}
.dashboard select {
  height: 32px;
  width: 80px;
  color: var(--text);
  cursor: pointer;
}
.ranges button {
  font-size: 12px;
  min-height: 30px;
  padding: 0 10px;
  color: var(--muted);
}
.ranges button:hover {
  background: var(--hover);
}
.ranges button[aria-pressed="true"] {
  background: var(--selected);
  color: var(--blue);
}
.cards,
.charts,
.info,
.cores {
  display: grid;
  gap: 10px;
  grid-template-columns: repeat(2, minmax(0, 1fr));
}
.panel {
  background: var(--surface);
  border: var(--border);
  border-radius: 10px;
  padding: 14px;
  min-width: 0;
}
.stat strong {
  font:
    600 24px/1.65 Consolas,
    monospace;
}
.bar {
  height: 4px;
  background: var(--raised);
  border-radius: 4px;
  overflow: hidden;
  margin-bottom: 8px;
}
.bar div {
  height: 100%;
  background: var(--accent);
}
.info b {
  color: var(--text);
  font-weight: 500;
  margin-left: 6px;
  user-select: text;
}
.full,
.plot:first-child {
  grid-column: 1/-1;
}
.cores {
  grid-template-columns: repeat(auto-fit, minmax(87px, 1fr));
  max-height: 148px;
  overflow: auto;
  border-top: var(--border);
  padding-top: 12px;
  color: var(--text);
}
.cores span {
  color: var(--muted);
  margin-right: 5px;
}
.cores .bar {
  margin: 5px 0;
}
.history {
  margin-top: 6px;
}
.legend {
  flex-wrap: wrap;
  font:
    13px Consolas,
    monospace;
  gap: 6px 16px;
  margin: 10px 0;
}
.graph {
  position: relative;
  height: 108px;
  margin-top: 4px;
  cursor: crosshair;
  background: repeating-linear-gradient(
    to bottom,
    var(--line) 0 1px,
    transparent 1px 25%
  );
  border-bottom: var(--border);
}
.graph svg {
  width: 100%;
  height: 100%;
}
.graph span {
  position: absolute;
  inset: 0;
  display: grid;
  place-items: center;
  font-size: 12px;
  color: var(--muted);
}
.cursor {
  position: absolute;
  top: 0;
  bottom: 0;
  border-left: 1px dashed var(--muted);
  pointer-events: none;
}
.axis {
  margin-top: 6px;
}
@container (min-width:760px) {
  .cards {
    grid-template-columns: repeat(4, minmax(0, 1fr));
  }
}
@container (max-width:665px) {
  .charts {
    grid-template-columns: minmax(0, 1fr);
  }
  .ranges button {
    padding: 0 7px;
  }
  .panel {
    padding: 12px;
  }
}
</style>
