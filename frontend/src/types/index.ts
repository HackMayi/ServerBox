export interface Server {
  ID: string;
  Name: string;
  Group: string;
  Host: string;
  User: string;
  Key: string;
  Port: number;
  Favorite: boolean;
  AuthMode?: `${"pass"}${"word"}` | "key" | "agent" | "gateway" | "";
  JumpID?: string;
}
export type SessionCode =
  | "connecting"
  | "connected"
  | "disconnected"
  | "locked"
  | "networkError"
  | "reconnecting"
  | "error";
export interface Session {
  id: string;
  server: Server;
  state: string;
  parent?: string;
  container?: string;
  label?: string;
  secret?: string;
  remember?: boolean;
  attempt?: number;
  timer?: ReturnType<typeof setTimeout>;
  files?: boolean;
  cwd?: string;
  since?: number;
  polled?: number;
  latency?: number;
  tunnelCount?: number;
  transferCount?: number;
  fileRevision?: number;
  tunnelsOpened?: boolean;
  dockerOpened?: boolean;
  logsOpened?: boolean;
  logTarget?: unknown;
  logTargets?: { container: string; name: string }[];
  metrics?: Record<string, number | string | null> | null;
}
export interface ProcessInfo {
  PID: number;
  PPID: number;
  UID: number;
  RSS: number;
  Seconds: number;
  CPU: number;
  Memory: number;
  User: string;
  State: string;
  Name: string;
  Start: string;
  Protected: boolean;
}
export interface ProcessDetail {
  Exe: string;
  Cwd: string;
  Cgroup: string;
  Threads: number;
  Nice: number;
  Priority: number;
  FD: number;
  VSZ: number;
  Swap: number;
}
export interface ListeningPort {
  Protocol: string;
  Address: string;
  Host: string;
  State: string;
  Port: number;
  Recv: number;
  Send: number;
  Owners: { Name: string; PID: number }[];
}
export interface ServiceInfo {
  Name: string;
  Description: string;
  State: string;
  Sub: string;
  Boot: string;
  Protected: boolean;
}
export interface DockerContainer {
  ID: string;
  Name: string;
  Image: string;
  State: string;
  Status: string;
  Ports: string;
  Project: string;
  Service: string;
  SwarmID: string;
  SwarmName: string;
  TaskID: string;
  Stack: string;
}
export interface SwarmRow {
  ID: string;
  Name: string;
  Image: string;
  Mode: string;
  Replicas: string;
  Ports: string;
  Stack: string;
  State: string;
  Desired: string;
  Node: string;
  Role: string;
  Availability: string;
  Status: string;
  Text: string;
  Kind: string;
  Revision: string;
}
export interface DockerStat {
  ID: string;
  CPU: string;
  Memory: string;
  MemPercent: string;
}
export interface DockerImage {
  ID: string;
  Repository: string;
  Tag: string;
  Size: string;
  Created: string;
}
export interface DockerDetail {
  Created: string;
  Started: string;
  Network: string;
  RestartPolicy: string;
  ExitCode: number;
  RestartCount: number;
  Mounts: { Type: string; Source: string; Destination: string; RW: boolean }[];
}
export interface TunnelConfig {
  localPort: number;
  host: string;
  remotePort: number;
  restore: boolean;
}
export interface TunnelList {
  online: boolean;
  items: {
    config: TunnelConfig;
    running: boolean;
    connections: number;
    error: string;
    elsewhere: boolean;
  }[];
}
export interface TransferTask {
  id: string;
  name: string;
  dir: string;
  upload: boolean;
  state: string;
  done: number;
  total: number;
  speed: number;
  error: string;
}
export interface SFTPEntry {
  name: string;
  dir: boolean;
  size: number;
  modified: number;
  blocked: boolean;
}
export interface EditorDocument {
  text: string;
  version: string;
  backup: string;
}
export interface BackupResult {
  Servers: Server[];
  Commands: string[];
}
export interface BackupPreview {
  Token: string;
  Source: string;
  Data: {
    Format: string;
    Version: number;
    CreatedAt: string;
    Servers: Omit<Server, "ID" | "Key">[];
    Commands: string[];
  };
  DuplicateServers: number;
  DuplicateCommands: number;
  ExistingServers: number;
  ExistingCommands: number;
}
