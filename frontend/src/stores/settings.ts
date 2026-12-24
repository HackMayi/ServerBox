import { defineStore } from "pinia";
import { ref, watch, type Ref } from "vue";
function preference<T>(
  key: string,
  fallback: T,
  valid: (value: unknown) => value is T,
): Ref<T> {
  let value = fallback;
  try {
    const parsed: unknown = JSON.parse(
      globalThis.localStorage?.getItem(key) ?? "null",
    );
    if (valid(parsed)) value = parsed;
  } catch {}
  const result = ref(value) as Ref<T>;
  watch(
    result,
    (next) => {
      try {
        globalThis.localStorage?.setItem(key, JSON.stringify(next));
      } catch {}
    },
    { deep: true },
  );
  return result;
}
const strings = (value: unknown): value is string[] =>
  Array.isArray(value) && value.every((item) => typeof item === "string");
const boolean = (value: unknown): value is boolean =>
  typeof value === "boolean";
const number = (value: unknown): value is number =>
  typeof value === "number" && Number.isFinite(value);
const timestamps = (value: unknown): value is Record<string, number> =>
  typeof value === "object" &&
  value !== null &&
  !Array.isArray(value) &&
  Object.values(value).every(number);
export const useSettingsStore = defineStore("settings", () => {
  // Persist an explicit allowlist of preferences, never session or authentication objects.
  const size = preference("size", 17, number);
  const commands = preference(
    "commands",
    ["docker ps", "docker stats", "free -h", "df -h"],
    strings,
  );
  const recent = preference("recent", [], strings);
  const autoRetry = preference("retry", true, boolean);
  const autoCopy = preference("autoCopy", false, boolean);
  const confirmSessionClose = preference("confirmSessionClose", true, boolean);
  const leftSize = preference("leftSize", 264, number);
  const rightSize = preference("rightSize", 260, number);
  const fileSize = preference("fileSize", 260, number);
  const lastSeen = preference("lastSeen", {}, timestamps);
  return {
    size,
    commands,
    recent,
    autoRetry,
    autoCopy,
    confirmSessionClose,
    leftSize,
    rightSize,
    fileSize,
    lastSeen,
  };
});
