import { isConnected } from "../terminal/sessionState.ts";
import { api as bridgeApi } from "../../bridge/client.ts";
import { getCurrentScope, onScopeDispose, shallowReactive, watch } from "vue";

export const intervals = [1, 3, 5, 10, 30];
const sessions = shallowReactive(new Map());
export const metricsFor = (id) => sessions.get(id);
const minute = 60000,
  hour = 60 * minute,
  day = 24 * hour;
const fields = [
  "cpu",
  "memory",
  "disk",
  "rx",
  "tx",
  "read",
  "write",
  "swap",
  "tcp",
  "load1",
];
const valid = (n) => Number.isFinite(n) && n >= 0;
const delta = (n, old) => (valid(old) && valid(n) && n >= old ? n - old : null);
const percent = (used, total) =>
  valid(total) && total > 0 && valid(used) && used <= total
    ? 100 * (used / total)
    : null;

function cpu(pair, previous) {
  const total = delta(pair?.[0], previous?.[0]);
  const idle = delta(pair?.[1], previous?.[1]);
  return total && idle !== null ? percent(total - idle, total) : null;
}

function rate(group, old, index, seconds, scale = 1) {
  if (!old || !(seconds > 0)) return null;
  let sum = null;
  for (const [name, pair] of Object.entries(group || {})) {
    const diff = delta(pair[index], old[name]?.[index]);
    if (diff !== null) sum = (sum ?? 0) + diff;
  }
  return sum === null ? null : (sum * scale) / seconds;
}

export function sample(raw, previous, time = Date.now()) {
  const { MemTotal, MemFree, Buffers, Cached, SwapTotal, SwapFree } = raw;
  const available = raw.MemAvailable ?? MemFree + Buffers + Cached;
  const used = delta(MemTotal, available),
    swapUsed = delta(SwapTotal, SwapFree);
  const seconds = (time - previous?.time) / 1000;
  const old =
    seconds > 0 && !(raw.uptime < previous?.raw.uptime)
      ? previous?.raw
      : undefined;
  const cores = Object.entries(raw.cores || {}).map(([id, pair]) => [
    id,
    cpu(pair, old?.cores?.[id]),
  ]);
  const metrics = {
    cpu: cpu(raw.cpu, old?.cpu),
    memory: percent(used, MemTotal),
    disk: percent(...(raw.disk || [])),
    rx: rate(raw.net, old?.net, 0, seconds),
    tx: rate(raw.net, old?.net, 1, seconds),
    os: raw.os || raw.kernel || null,
    time,
  };
  return {
    ...metrics,
    metrics,
    raw,
    cores,
    used,
    swapUsed,
    swap: percent(swapUsed, SwapTotal),
    read: rate(raw.io, old?.io, 0, seconds, 512),
    write: rate(raw.io, old?.io, 1, seconds, 512),
    load1: raw.load?.[0] ?? null,
    tcp: raw.tcp ?? null,
  };
}

// Keep full resolution for the last hour, and one end-of-minute snapshot for a day.
const prefix = "serverbox.metrics.v1.";
function restore(key) {
  try {
    const rows = JSON.parse(localStorage.getItem(prefix + key) || "[]");
    const now = Date.now(),
      points = [];
    for (const [time, gap, ...values] of rows.slice(-1441)) {
      if (
        !valid(time) ||
        time <= (points.at(-1)?.time ?? now - day) ||
        time > now ||
        values.length !== fields.length
      )
        continue;
      const point = { time, gap: !!gap };
      fields.forEach(
        (field, i) => (point[field] = valid(values[i]) ? values[i] : null),
      );
      points.push(point);
    }
    return points;
  } catch {
    return [];
  }
}

function persist(job) {
  if (!job.key || !job.minutes.length) return;
  try {
    const rows = job.minutes.map((p) => [
      p.time,
      +p.gap,
      ...fields.map((k) => (valid(p[k]) ? +p[k].toFixed(2) : null)),
    ]);
    const name = prefix + job.key;
    const others = Object.keys(localStorage).filter(
      (k) => k.startsWith(prefix) && k !== name,
    );
    if (others.length >= 8) {
      const last = (k) => {
        try {
          return JSON.parse(localStorage.getItem(k)).at(-1)[0];
        } catch {
          return 0;
        }
      };
      const sorted = others
        .map((k) => [k, last(k)])
        .sort((a, b) => a[1] - b[1]);
      for (const [k] of sorted.slice(0, -7)) localStorage.removeItem(k);
    }
    localStorage.setItem(name, JSON.stringify(rows));
  } catch {
    /* Storage may be disabled or full. In-memory history remains available. */
  }
}

function record(job, data) {
  const { recent, minutes } = job;
  const p = {
    time: data.time,
    gap:
      !job.current ||
      data.time - job.current.time > (job.interval * 2 + 4) * 1000,
  };
  for (const k of fields) p[k] = data[k];
  for (const list of [recent, minutes]) {
    while (list.length && list.at(-1).time >= p.time) list.pop();
  }
  recent.push(p);
  const next =
    Math.floor(minutes.at(-1)?.time / minute) !== Math.floor(p.time / minute);
  if (next) minutes.push({ ...p });
  else minutes[minutes.length - 1] = { ...p, gap: p.gap || minutes.at(-1).gap };
  for (const [list, span, max] of [
    [recent, hour, 3601],
    [minutes, day, 1441],
  ]) {
    while (list.length > max || list[0].time < p.time - span) list.shift();
  }
  if (next) persist(job);
}

export function historyFor(job, span) {
  if (!job) return [];
  const start = job.time - span;
  const cutoff =
    span > hour ? job.time - minute : (job.recent[0]?.time ?? Infinity);
  return job.minutes
    .filter((p) => p.time >= start && p.time < cutoff)
    .concat(job.recent.filter((p) => p.time >= Math.max(start, cutoff)));
}

export function setIntervalSeconds(id, seconds) {
  const job = sessions.get(id);
  if (!job || !intervals.includes(seconds)) return;
  job.interval = seconds;
  if (!job.busy) job.schedule();
}

function createJob(key) {
  const job = shallowReactive({
    key,
    interval: 5,
    recent: [],
    minutes: key ? restore(key) : [],
    time: Date.now(),
    current: null,
    tabs: [],
    busy: false,
    error: "",
    started: 0,
  });
  let timer;
  job.schedule = () => {
    clearTimeout(timer);
    timer = setTimeout(
      poll,
      Math.max(0, job.started + job.interval * 1000 - Date.now()),
    );
  };
  job.stop = () => {
    clearTimeout(timer);
    job.tabs = [];
    persist(job);
  };
  async function poll() {
    const tab = job.tabs[0];
    if (!tab || job.busy) return;
    job.started = Date.now();
    job.busy = true;
    try {
      const raw = await bridgeApi.Metrics(tab.id);
      if (!job.tabs.includes(tab)) return;
      const data = sample(raw, job.current);
      record(job, data);
      job.current = data;
      job.time = data.time;
      job.error = "";
    } catch {
      if (!job.tabs.includes(tab)) return;
      job.current = null;
      job.time = Date.now();
      job.error = "采集失败，等待重试";
      if (job.tabs.length > 1) job.tabs.push(job.tabs.shift());
    } finally {
      job.busy = false;
      for (const t of job.tabs) t.metrics = job.current?.metrics ?? null;
      if (job.tabs.length) job.schedule();
    }
  }
  job.poll = poll;
  return job;
}

export function useMetrics(tabs) {
  const jobs = new Map();
  const save = () => jobs.forEach(persist);
  globalThis.addEventListener?.("pagehide", save);
  const stop = watch(
    () => tabs.value.map((t) => [t, t.id, t.server?.ID, t.state, t.container]),
    (rows) => {
      const groups = new Map();
      for (const [t, id, server, state, container] of rows) {
        if (!id || container || !isConnected(state)) {
          t.metrics = null;
          continue;
        }
        const key = server
          ? JSON.stringify([
              server,
              t.server.Host,
              t.server.Port,
              t.server.User,
            ])
          : `tab:${id}`;
        if (!groups.has(key)) groups.set(key, []);
        groups.get(key).push(t);
      }
      for (const [key, job] of jobs) {
        for (const t of job.tabs) {
          if (!groups.get(key)?.includes(t)) {
            sessions.delete(t.id);
            t.metrics = null;
          }
        }
        if (!groups.has(key)) {
          job.stop();
          jobs.delete(key);
        }
      }
      for (const [key, group] of groups) {
        const job = jobs.get(key) || createJob(group[0].server?.ID ? key : "");
        job.tabs = group;
        for (const t of group) {
          sessions.set(t.id, job);
          t.metrics = job.current?.metrics ?? null;
        }
        if (!jobs.has(key)) {
          jobs.set(key, job);
          job.poll();
        }
      }
    },
    { immediate: true },
  );
  function dispose() {
    stop();
    globalThis.removeEventListener?.("pagehide", save);
    for (const job of jobs.values()) {
      for (const t of job.tabs) {
        sessions.delete(t.id);
        t.metrics = null;
      }
      job.stop();
    }
    jobs.clear();
  }
  if (getCurrentScope()) onScopeDispose(dispose);
  return dispose;
}

export function bytes(n) {
  if (!valid(n)) return "—";
  const i = Math.min(4, Math.floor(Math.log2(Math.max(1, n)) / 10));
  return `${(n / 1024 ** i).toFixed(i ? 1 : 0)} ${["B", "KiB", "MiB", "GiB", "TiB"][i]}`;
}
export const speed = (n) => (valid(n) ? `${bytes(n)}/s` : "—");
export const pct = (n) => (valid(n) ? `${n.toFixed(1)}%` : "—");

export function chartPath(points, key, end, span, peak) {
  let path = "",
    connected = false,
    last;
  for (const p of points) {
    if (!valid(p[key])) {
      connected = false;
      continue;
    }
    const x = (1 - (end - p.time) / span) * 400,
      y = 97 - (94 * p[key]) / peak;
    const move = !connected || p.gap || p.time - last > 120000;
    path += `${move ? "M" : "L"}${x.toFixed(2)} ${y.toFixed(2)}${move ? "h0.1" : ""}`;
    connected = true;
    last = p.time;
  }
  return path;
}
