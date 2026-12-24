import { sessionCode, isInterrupted } from "../terminal/sessionState.ts";
import { api as bridgeApi } from "../../bridge/client.ts";
import { computed, onScopeDispose, ref, watch } from "vue";

export const metrics = { cpu: "CPU", memory: "内存", disk: "磁盘" };
export const checks = {
  docker: "Docker 异常退出",
  systemd: "systemd 服务失败",
};
const defaults = {
  enabled: false,
  cpu: 90,
  memory: 85,
  disk: 90,
  seconds: 60,
  cooldown: 10,
  recovery: true,
  ssh: true,
  desktop: false,
  docker: false,
  systemd: false,
  until: 0,
};
const key = ["ServerBox", "alerts", "v1"].join(".");
const clean = (text) =>
  String(text ?? "")
    .replace(/[\p{Cc}\p{Cf}]/gu, " ")
    .trim()
    .slice(0, 200);

export function alertRule(input = {}) {
  const rule = { ...defaults };
  for (const [k, fallback] of Object.entries(defaults)) {
    const value = input?.[k];
    if (typeof fallback === "boolean") {
      if (typeof value === "boolean") rule[k] = value;
    } else if (Number.isSafeInteger(value) && value >= 0) {
      rule[k] = Math.min(
        value,
        { seconds: 3600, cooldown: 1440, until: 8640000000000000 }[k] ?? 100,
      );
    }
  }
  return rule;
}

export function createAlerts(storage, api, now = Date.now) {
  const warning = ref(""),
    desktopError = ref(""),
    status = ref(new Map());
  let saved;
  try {
    saved = JSON.parse(storage()?.getItem(key) || "{}");
  } catch {
    warning.value = "本地记录读取失败";
  }
  const rules = ref(new Map());
  if (Array.isArray(saved?.rules))
    for (const pair of saved.rules) {
      if (Array.isArray(pair) && typeof pair[0] === "string")
        rules.value.set(pair[0], alertRule(pair[1]));
    }
  const history = ref(
    Array.isArray(saved?.history)
      ? saved.history
          .filter(
            (e) =>
              e &&
              typeof e.name === "string" &&
              typeof e.text === "string" &&
              typeof e.id === "string" &&
              Number.isFinite(e.time),
          )
          .slice(0, 300)
      : [],
  );
  const unread = computed(() => history.value.filter((e) => !e.read).length);
  function save() {
    try {
      storage()?.setItem(
        key,
        JSON.stringify({ rules: [...rules.value], history: history.value }),
      );
      warning.value = "";
    } catch {
      warning.value = "无法保存到本机，本次更改仅在当前窗口有效";
    }
  }
  function configure(id, rule) {
    rules.value.set(id, alertRule(rule));
    save();
  }
  function mark(entry) {
    for (const e of history.value) if (!entry || entry === e) e.read = true;
    save();
  }
  function clear() {
    history.value = [];
    save();
  }

  function useAlerts(tabs, notify) {
    const hosts = new Map();
    let pending = 0;
    function publish(host, text, recovered) {
      const time = now(),
        muted = time < host.rule.until;
      const entry = {
        time,
        id: host.id,
        name: host.name,
        text,
        recovered,
        muted,
        read: false,
      };
      history.value = [entry, ...history.value.slice(0, 299)];
      save();
      if (muted) return;
      const body = `${host.name} · ${text}`;
      notify(body);
      if (host.rule.desktop) {
        Promise.resolve()
          .then(() => api().AlertDesktop(body))
          .then(
            () => {
              desktopError.value = "";
            },
            () => {
              desktopError.value = "桌面提醒发送失败，请检查 Windows 通知设置";
            },
          );
      }
    }
    function sample(host, type, bad, time, detail, label, duration = 0) {
      const state = (host.events[type] ??= {});
      if (type in metrics && time <= state.time) return;
      if (time - state.time > 60000) state.start = undefined;
      state.time = time;
      if (bad == null) {
        state.start = undefined;
        return;
      }
      if (!bad) {
        if (state.active && host.rule.recovery)
          publish(host, `${label}已恢复`, true);
        state.active = false;
        state.start = undefined;
        return;
      }
      state.start ??= time;
      if (
        state.active ||
        time - state.start < duration * 1000 ||
        now() - state.last < host.rule.cooldown * 60000
      )
        return;
      state.active = true;
      state.items = undefined;
      state.last = now();
      publish(host, detail, false);
    }
    function poll() {
      const due = [...hosts.values()].flatMap((host) =>
        Object.entries(checks).map(([type, label]) => ({
          host,
          type,
          label,
          due: host.next[type] ?? 0,
        })),
      );
      for (const { host, type, label } of due.sort((a, b) => a.due - b.due)) {
        const session = host.session;
        if (
          !session ||
          !host.rule[type] ||
          pending >= 2 ||
          host.busy[type] ||
          now() < host.next[type]
        )
          continue;
        const token = (host.busy[type] = {});
        const valid = () =>
          hosts.get(host.id) === host &&
          host.busy[type] === token &&
          host.session === session &&
          host.rule[type];
        host.next[type] = now() + 120000;
        pending++;
        (async () => {
          try {
            const items = await api().AlertCheck(session, type);
            if (!valid()) return;
            if (!Array.isArray(items)) throw Error();
            status.value.delete(`${host.id}/${type}`);
            const names = items
              .slice(0, 3)
              .map((x) => clean(x).slice(0, 48))
              .join("、");
            const previous = host.events[type];
            if (
              previous?.active &&
              now() - previous.last >= host.rule.cooldown * 60000 &&
              items.some((item) => !previous.items?.includes(item))
            )
              previous.active = false;
            sample(
              host,
              type,
              items.length > 0,
              now(),
              `${label} ${items.length} 项 · ${names}`,
              type === "docker" ? "Docker 检查" : "systemd 检查",
            );
            const event = host.events[type];
            if (!event.active || !event.items) event.items = items;
            else
              event.items = event.items.filter((item) => items.includes(item));
          } catch {
            if (valid())
              status.value.set(
                `${host.id}/${type}`,
                `${label}检查失败，请确认工具和权限`,
              );
          } finally {
            pending--;
            if (host.busy[type] === token) delete host.busy[type];
          }
        })();
      }
    }
    function resetCheck(host, type) {
      delete host.busy[type];
      status.value.delete(`${host.id}/${type}`);
    }
    function update(rows) {
      const groups = new Map();
      for (const t of rows) {
        if (!t.id || !rules.value.get(t.id)?.enabled) continue;
        if (!groups.has(t.id)) groups.set(t.id, []);
        groups.get(t.id).push(t);
      }
      for (const [id, host] of hosts)
        if (!groups.has(id)) {
          for (const k of Object.keys(checks)) resetCheck(host, k);
          hosts.delete(id);
        }
      for (const [id, group] of groups) {
        const rule = rules.value.get(id);
        const host = hosts.get(id) ?? {
          id,
          events: {},
          next: {},
          busy: {},
          rule,
        };
        hosts.set(id, host);
        host.name = clean(group[0].name) || id;
        const connected = group.filter(
          (t) => sessionCode(t.state) === "connected",
        );
        const session = connected[0]?.session;
        for (const k of Object.keys(checks)) {
          if (!rule[k] || session !== host.session) resetCheck(host, k);
          if (!rule[k]) delete host.events[k];
        }
        host.session = session;
        const previous = host.rule;
        host.rule = rule;
        const interrupted = group.some((t) => isInterrupted(t.state));
        if (!rule.ssh) delete host.events.ssh;
        else if (interrupted || connected.length === group.length) {
          sample(host, "ssh", interrupted, now(), "SSH 网络中断", "SSH 连接");
        }
        const data = connected
          .map((t) => t.metrics)
          .filter((m) => Number.isFinite(m?.time))
          .sort((a, b) => b.time - a.time)[0];
        for (const [k, label] of Object.entries(metrics)) {
          if (
            !rule[k] ||
            previous[k] !== rule[k] ||
            previous.seconds !== rule.seconds
          )
            delete host.events[k];
          if (!rule[k]) continue;
          if (!data || now() - data.time > 60000 || data.time > now() + 5000) {
            if (host.events[k]) host.events[k].start = undefined;
            continue;
          }
          const v = data[k];
          const bad =
            Number.isFinite(v) && v >= 0 && v <= 100 ? v >= rule[k] : null;
          sample(
            host,
            k,
            bad,
            data.time,
            `${label} ${v}% · 阈值 ${rule[k]}%`,
            label,
            rule.seconds,
          );
        }
      }
      poll();
    }
    watch(
      () => [
        Array.from(rules.value),
        tabs.value
          .filter((t) => !t.container)
          .map((t) => ({
            id: t.server?.ID,
            name: t.server?.Name,
            state: t.state,
            session: t.id,
            metrics: t.metrics && { ...t.metrics },
          })),
      ],
      ([, rows]) => update(rows),
      { immediate: true },
    );
    const timer = setInterval(poll, 15000);
    onScopeDispose(() => {
      clearInterval(timer);
      hosts.clear();
      status.value.clear();
    });
    return { unread };
  }
  return {
    rules,
    history,
    unread,
    warning,
    desktopError,
    status,
    configure,
    mark,
    clear,
    useAlerts,
  };
}

export const alerts = createAlerts(
  () => globalThis.localStorage,
  () => bridgeApi,
);
export const { useAlerts } = alerts;
