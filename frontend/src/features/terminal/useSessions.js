import { nextTick, onScopeDispose } from "vue";
import { logActivity } from "../../composables/activity.js";
import { visibleSessions } from "./workspace.js";
import {
  sessionCode,
  sessionText,
  reconnectState,
  retryDelay,
  isConnected,
} from "./sessionState.ts";

export function useSessions({
  sessions: { tabs, selected, panes },
  workspace: { mode, layout, slots, layouts },
  settings: { lastSeen, recent, autoRetry, confirmSessionClose },
  pending,
  clock,
  handlers: { show, navigate, containerTerminal, unlock, notify },
}) {
  let disposed = false;
  onScopeDispose(() => {
    disposed = true;
    for (const tab of tabs.value) clearTimeout(tab.timer);
  });

  function openServer(s, duplicate = false) {
    const found = tabs.value.find(
      (t) =>
        !t.container &&
        t.server.ID === s.ID &&
        ["Host", "Port", "User", "Key", "AuthMode", "JumpID"].every(
          (k) => t.server[k] === s[k],
        ),
    );
    if (found && !duplicate) {
      select(found.id);
      return;
    }
    launch(s, "");
  }
  function launch(s, pass, remember = false) {
    const id = crypto.randomUUID();
    tabs.value.push({
      id,
      server: { ...s },
      state: sessionText("connecting"),
      secret: pass,
      remember,
    });
    select(id);
  }
  function select(id) {
    mode.value = "terminal";
    if (
      !slots.value.includes(id) &&
      slots.value.length === layouts[layout.value][2]
    )
      slots.value = slots.value.map((old) =>
        old === selected.value ? id : old,
      );
    selected.value = id;
    slots.value = visibleSessions(
      tabs.value.map((t) => t.id),
      id,
      slots.value,
      layouts[layout.value][2],
    );
    nextTick(() => {
      if (disposed) return;
      panes[id]?.focus();
      document
        .getElementById(id)
        ?.scrollIntoView({ block: "nearest", inline: "nearest" });
    });
  }
  function requestClose(t) {
    if (isConnected(t.state) && confirmSessionClose.value) {
      pending.value = t;
      show("close");
    } else close(t.id);
  }
  function close(id) {
    for (const child of tabs.value.filter((t) => t.parent === id))
      close(child.id);
    const i = tabs.value.findIndex((t) => t.id === id);
    if (i < 0) return;
    if (!tabs.value[i].container) logActivity("关闭会话", tabs.value[i].server);
    clearTimeout(tabs.value[i].timer);
    tabs.value.splice(i, 1);
    if (selected.value === id)
      select(
        slots.value.find((other) => other !== id) ||
          tabs.value[Math.max(0, i - 1)]?.id ||
          "",
      );
    slots.value = visibleSessions(
      tabs.value.map((t) => t.id),
      selected.value,
      slots.value,
      layouts[layout.value][2],
    );
  }
  function sessionStatus(t, state) {
    if (disposed) return;
    clearTimeout(t.timer);
    t.state = state;
    if (t.container) return;
    if (isConnected(state)) {
      logActivity("SSH 已连接", t.server);
      t.since = clock.value;
      lastSeen.value = { ...lastSeen.value, [t.server.ID]: Date.now() };
      recent.value = [
        t.server.ID,
        ...recent.value.filter((id) => id !== t.server.ID),
      ].slice(0, 15);
      t.timer = setTimeout(() => (t.attempt = 0), 30000);
      return;
    }
    if (sessionCode(state) !== "networkError") return;
    const tries = t.attempt || 0;
    const delay = retryDelay(state, autoRetry.value, tries);
    if (delay === null) {
      t.state = sessionText("networkError", state.replace(/^NETWORK:\s*/, ""));
      return;
    }
    t.state = reconnectState(delay, tries + 1);
    t.timer = setTimeout(() => {
      if (autoRetry.value) replaceSession(t.id, t.server, "", false, tries + 1);
      else t.state = sessionText("disconnected");
    }, delay * 1000);
  }
  function replaceSession(old, server, secret, remember = false, attempt = 0) {
    const i = tabs.value.findIndex((t) => t.id === old);
    if (i < 0) return;
    const id = crypto.randomUUID();
    const previous = tabs.value[i];
    clearTimeout(previous.timer);
    tabs.value[i] = {
      id,
      server,
      state: sessionText("connecting"),
      secret,
      remember,
      attempt,
      files: previous.files,
      tunnelsOpened: previous.tunnelsOpened,
      dockerOpened: previous.dockerOpened,
      logsOpened: previous.logsOpened,
      logTarget: previous.logTarget,
      logTargets: previous.logTargets,
    };
    slots.value = slots.value.map((x) => (x === old ? id : x));
    for (const child of tabs.value.filter((t) => t.parent === old))
      child.parent = id;
    if (selected.value === old) {
      const previousMode = mode.value;
      select(id);
      if (previousMode !== "terminal") navigate(previousMode);
    }
  }
  function retry(t) {
    if (t.container) {
      const parent = tabs.value.find((p) => p.id === t.parent);
      if (!isConnected(parent?.state)) return notify("请先重新连接主机");
      const old = t.id;
      select(t.parent);
      containerTerminal(t.container, t.label);
      close(old);
      return;
    }
    if (
      (t.server.Key ||
        t.server.AuthMode === "agent" ||
        t.server.AuthMode === "gateway") &&
      sessionCode(t.state) !== "locked"
    )
      replaceSession(t.id, t.server, "");
    else unlock(t.server, t.id);
  }

  return {
    openServer,
    launch,
    select,
    requestClose,
    close,
    sessionStatus,
    replaceSession,
    retry,
  };
}
