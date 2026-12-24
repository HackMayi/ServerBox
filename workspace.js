export function reportDirectory(value) {
  const match = /^file:\/\/[^/]*(\/.*)$/.exec(value);
  if (!match) return;
  try {
    const path = decodeURIComponent(match[1]);
    if (!/[\x00-\x1f\x7f]/.test(path)) return path;
  } catch {
    return;
  }
}
export function directoryCommand(path) {
  if (!path.startsWith("/") || /[\x00-\x1f\x7f]/.test(path))
    throw Error("无效的远程目录");
  return `cd -- '${path.replaceAll("'", "'\\''")}'`;
}
// The user runs this in the current Bash session only. Preserve existing prompt hooks.
export const bashIntegration = `__sb_pwd(){ printf '\\033]7;file://%s\\007' "\${PWD//%/%25}"; }; if [[ "\${PROMPT_COMMAND[*]}" != *__sb_pwd* ]]; then if [[ "$(declare -p PROMPT_COMMAND 2>/dev/null)" == 'declare -a '* ]]; then PROMPT_COMMAND+=(__sb_pwd); else PROMPT_COMMAND="__sb_pwd;\${PROMPT_COMMAND:-:}"; fi; fi; __sb_pwd`;
export function visibleSessions(ids, selected, slots, count) {
  const visible = slots.filter((id) => ids.includes(id)).slice(0, count);
  if (selected && !visible.includes(selected)) {
    if (visible.length === count) visible.pop();
    visible.push(selected);
  }
  for (const id of ids)
    if (visible.length < count && !visible.includes(id)) visible.push(id);
  return visible;
}
