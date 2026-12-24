import { ref, computed, watch } from "vue";
const key = "serverbox.theme";
const defaults = { mode: "auto", light: "07:00", dark: "19:00" };
export function validTimes(light, dark) {
  const time = /^(?:[01]\d|2[0-3]):[0-5]\d$/;
  return time.test(light) && time.test(dark) && light !== dark;
}
export function themeAt({ mode, light, dark }, date) {
  if (mode === "light" || mode === "dark") return mode;
  const now = [date.getHours(), date.getMinutes()]
    .map((n) => String(n).padStart(2, "0"))
    .join(":");
  return (
    light < dark ? now >= light && now < dark : now >= light || now < dark
  )
    ? "light"
    : "dark";
}
function load() {
  try {
    const saved = JSON.parse(localStorage.getItem(key));
    if (
      saved &&
      ["auto", "light", "dark"].includes(saved.mode) &&
      validTimes(saved.light, saved.dark)
    )
      return saved;
  } catch {}
  return { ...defaults };
}
export const appearance = ref(load());
const now = ref(new Date());
export const activeTheme = computed(() => themeAt(appearance.value, now.value));
export function startTheme() {
  const refresh = () => {
    now.value = new Date();
  };
  watch(
    activeTheme,
    (value) => (document.documentElement.dataset.theme = value),
    { immediate: true, flush: "sync" },
  );
  watch(
    appearance,
    (value) => {
      refresh();
      localStorage.setItem(key, JSON.stringify(value));
    },
    { deep: true },
  );
  window.addEventListener("focus", refresh);
  document.addEventListener("visibilitychange", refresh);
  window.addEventListener("storage", (event) => {
    if (event.key === key) appearance.value = load();
  });
  let timer;
  function schedule() {
    refresh();
    timer = setTimeout(schedule, 60000 - (Date.now() % 60000));
  }
  schedule();
  if (import.meta.hot) import.meta.hot.dispose(() => clearTimeout(timer));
}
export const terminalPalette = {
  dark: {
    background: "#090d13",
    foreground: "#e6edf3",
    cursor: "#58a6ff",
    green: "#56d488",
    blue: "#58a6ff",
    cyan: "#4ed4ca",
  },
  light: {
    background: "#ffffff",
    foreground: "#1b2a40",
    cursor: "#075eb9",
    cursorAccent: "#ffffff",
    selectionBackground: "#bcdcff",
    black: "#172133",
    red: "#b42335",
    green: "#08734b",
    yellow: "#885100",
    blue: "#075eb9",
    magenta: "#8234aa",
    cyan: "#006c7d",
    white: "#47586e",
    brightBlack: "#59677a",
    brightRed: "#cb253a",
    brightGreen: "#008052",
    brightYellow: "#996100",
    brightBlue: "#006bd4",
    brightMagenta: "#9441c0",
    brightCyan: "#007a88",
    brightWhite: "#263a52",
  },
};
