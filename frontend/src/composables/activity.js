import { shallowRef } from "vue";
export const activity = shallowRef([]);
export function logActivity(action, server) {
  activity.value = [
    { time: new Date().toLocaleTimeString(), action, name: server?.Name || "" },
    ...activity.value.slice(0, 19),
  ];
}
