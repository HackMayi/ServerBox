import {
  LayoutDashboard,
  SquareTerminal,
  FolderOpen,
  Container,
  ScrollText,
  Cable,
  ArchiveRestore,
  Users,
  Settings2,
  KeyRound,
  Command,
  Activity,
  Workflow,
  ListChecks,
  Network,
  Blocks,
  Bell,
} from "lucide-vue-next";
export const railNavigation = [
  ["overview", LayoutDashboard, "首页", "服务器总览"],
  ["terminal", SquareTerminal, "终端", "SSH 终端"],
  ["files", FolderOpen, "文件", "SFTP 文件管理"],
  ["dashboard", Activity, "监控", "系统监控"],
  ["processes", Workflow, "进程", "进程管理"],
  ["services", Blocks, "服务", "系统服务"],
  ["ports", Network, "端口", "监听端口"],
  ["docker", Container, "Docker", "Docker 管理"],
  ["logs", ScrollText, "日志", "实时日志"],
  ["tunnels", Cable, "隧道", "SSH 隧道"],
];
export const titleNavigation = [
  ["alerts", Bell, "告警", "告警中心"],
  ["automation", ListChecks, "运维", "批量任务与长期监控"],
  ["backup", ArchiveRestore, "备份", "备份与恢复"],
  ["team", Users, "团队", "团队网关与授权"],
  ["commands", Command, "命令", "常用命令"],
  ["keys", KeyRound, "密钥", "密钥管理"],
  ["settings", Settings2, "设置", "设置与外观"],
];
export const navigation = [...railNavigation, ...titleNavigation];
export const dialogPages = new Set(["commands", "keys", "settings"]);
export const labels = Object.fromEntries(
  navigation.map(([id, , , name]) => [id, name]),
);
export const hostPages = new Set([
  "dashboard",
  "processes",
  "services",
  "ports",
  "docker",
  "logs",
  "tunnels",
]);
export function matchCommands(entries, query) {
  const parts = query.trim().toLowerCase().split(/\s+/);
  return entries
    .filter((item) => {
      const text = [item.label, item.hint, item.keywords]
        .join(" ")
        .toLowerCase();
      return parts.every((part) => text.includes(part));
    })
    .slice(0, 80);
}
