<script setup>
import { computed } from "vue";
import {
  metricsFor,
  historyFor,
  chartPath,
  pct,
  bytes,
  speed,
} from "./metrics.js";
const props = defineProps(["id"]);
const job = computed(() => metricsFor(props.id));
const data = computed(() => job.value?.current);
const bars = computed(() => {
  const d = data.value;
  if (!d) return [];
  return [
    ["CPU", d.cpu, pct(d.cpu), "var(--blue)"],
    ["内存", d.memory, capacity(d.used, d.raw.MemTotal), "var(--cyan)"],
    ["磁盘 /", d.disk, capacity(...(d.raw.disk || [])), "var(--purple)"],
  ];
});
function capacity(used, total) {
  return used == null || !total
    ? "—"
    : `${bytes(used * 1024)} / ${bytes(total * 1024)}`;
}
const paths = computed(() => {
  const points = historyFor(job.value, 60000);
  const peak = Math.max(1, ...points.flatMap((p) => [p.rx, p.tx]));
  return ["rx", "tx"].map((key) =>
    chartPath(points, key, job.value.time, 60000, peak),
  );
});
</script>
<template>
  <section>
    <h3>服务器状态 <i :class="{ live: !!data }" /></h3>
    <small style="overflow-wrap: anywhere">{{
      !job
        ? "连接后显示 Linux 资源用量"
        : job.error || (data ? data.os || "Linux" : "正在采集…")
    }}</small>
    <div
      v-for="[name, p, value, color] in bars"
      :key="name"
      class="meter"
      :title="pct(p)"
    >
      <div class="row">
        {{ name }}<code>{{ value }}</code>
      </div>
      <div class="track">
        <div :style="{ width: (p ?? 0) + '%', background: color }" />
      </div>
    </div>
    <template v-if="data">
      <div class="row network">网络流量 <small>近 60 秒</small></div>
      <svg
        class="chart"
        viewBox="0 0 400 100"
        fill="none"
        role="img"
        aria-label="近一分钟网络收发速率"
      >
        <path
          v-for="(line, i) in paths"
          :key="i"
          :d="line"
          :stroke="i ? 'var(--cyan)' : 'var(--blue)'"
          stroke-linecap="round"
          vector-effect="non-scaling-stroke"
        />
      </svg>
      <div class="row" style="flex-wrap: wrap">
        <small style="color: var(--blue)">↓ {{ speed(data.rx) }}</small
        ><small style="color: var(--cyan)">↑ {{ speed(data.tx) }}</small>
      </div>
    </template>
  </section>
</template>
