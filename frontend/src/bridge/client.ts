import type {
  Server,
  ProcessInfo,
  ProcessDetail,
  ListeningPort,
  ServiceInfo,
  DockerContainer,
  SwarmRow,
  DockerStat,
  DockerImage,
  DockerDetail,
  TunnelConfig,
  TunnelList,
  TransferTask,
  SFTPEntry,
  EditorDocument,
  BackupResult,
  BackupPreview,
} from "../types/index.ts";
import type {
  OperationScript,
  OperationRequest,
  OperationPreview,
  OperationTask,
  HistoryRule,
  HistoryPage,
} from "../types/automation.ts";
import type {
  ProductStatus,
  ProductPreferences,
  ProductUpdate,
  ProductDownload,
} from "../types/product.ts";
import type {
  GatewayStatus,
  GatewayDeployRequest,
  GatewayDeployResult,
  GatewayRemoveDeployRequest,
  GatewayProfile,
  GatewayMember,
} from "../types/gateway.ts";
export interface SSHConfigPreview {
  Token: string;
  Source: string;
  Hosts: { Alias: string; Server: Server; Issues: string[] }[];
}
export interface MCPGrant {
  service: string;
  container: string;
  directory: string;
  file: string;
  runbook: "" | "reload-nginx";
  write: boolean;
  all?: boolean;
}
export interface MCPPolicy {
  enabled: boolean;
  restricted?: boolean;
  disabled?: string[];
  grants: Record<string, MCPGrant>;
}
export interface AppAPI {
  MCPSettings(): Promise<MCPPolicy>;
  SetMCPSettings(policy: MCPPolicy): Promise<void>;
  MCPCursorConfig(): Promise<string>;
  SSHConfigOpen(): Promise<SSHConfigPreview | null>;
  SSHConfigImport(token: string, aliases: string[]): Promise<Server[]>;
  HistoryRules(): Promise<HistoryRule[]>;
  SaveHistoryRule(rule: HistoryRule): Promise<HistoryRule>;
  DeleteHistoryRule(id: string): Promise<void>;
  ReadHistory(
    ruleID: string,
    before: number,
    limit: number,
  ): Promise<HistoryPage>;
  StartOperations(): Promise<void>;
  ProductSettings(): Promise<ProductStatus>;
  SetProductSettings(preferences: ProductPreferences): Promise<void>;
  CheckProductUpdate(): Promise<ProductUpdate>;
  DownloadProductUpdate(confirmed: boolean): Promise<ProductDownload>;
  OpenUpdateDownload(): Promise<void>;
  InstallProductUpdate(confirmed: boolean): Promise<void>;
  CloseProductSSH(): Promise<void>;
  NewWorkspaceWindow(): Promise<ProductStatus>;
  OperationScripts(): Promise<OperationScript[]>;
  SaveOperationScript(script: OperationScript): Promise<OperationScript>;
  DeleteOperationScript(id: string): Promise<void>;
  PrepareOperation(request: OperationRequest): Promise<OperationPreview>;
  StartOperation(token: string, confirmed: boolean): Promise<string>;
  OperationTasks(): Promise<OperationTask[]>;
  CancelOperation(id: string): Promise<void>;
  Servers(): Promise<Server[]>;
  Save(servers: Server[]): Promise<void>;
  PickKey(): Promise<string>;
  ProtectKey(server: Server, text: string): Promise<string>;
  RememberLogin(server: Server, secret: string): Promise<void>;
  Forget(server: Server): Promise<void>;
  CloseToTray(): Promise<boolean>;
  SetCloseToTray(enabled: boolean): Promise<void>;
  Connect(
    id: string,
    server: Server,
    secret: string,
    cols: number,
    rows: number,
  ): Promise<void>;
  Open(
    id: string,
    server: Server,
    secret: string,
    remember: boolean,
  ): Promise<void>;
  Close(id: string): Promise<void>;
  Read(id: string): Promise<string>;
  Input(id: string, data: string): Promise<void>;
  Resize(id: string, cols: number, rows: number): Promise<void>;
  Latency(id: string): Promise<number>;
  ContainerShell(
    parent: string,
    id: string,
    container: string,
    cols: number,
    rows: number,
  ): Promise<void>;
  Metrics(id: string): Promise<Record<string, unknown>>;
  AlertDesktop(text: string): Promise<void>;
  AlertCheck(id: string, kind: string): Promise<string[]>;
  ListProcesses(id: string): Promise<ProcessInfo[]>;
  ProcessArgs(id: string, pid: number, stamp: string): Promise<string>;
  ProcessDetail(id: string, pid: number, stamp: string): Promise<ProcessDetail>;
  SignalProcess(
    id: string,
    process: ProcessInfo,
    signal: string,
    confirmed: boolean,
  ): Promise<void>;
  ListPorts(id: string): Promise<ListeningPort[]>;
  ListServices(id: string): Promise<ServiceInfo[]>;
  ServiceConfig(id: string, name: string): Promise<string>;
  ServiceAction(id: string, name: string, action: string): Promise<void>;
  StartServiceLogs(id: string, name: string): Promise<string>;
  ReadServiceLogs(key: string): Promise<string>;
  StopServiceLogs(key: string): Promise<void>;
  DockerContainers(id: string): Promise<DockerContainer[]>;
  DockerStats(id: string): Promise<DockerStat[]>;
  DockerImages(id: string): Promise<DockerImage[]>;
  DockerInspect(id: string, target: string): Promise<DockerDetail>;
  DockerAction(id: string, action: string, target: string): Promise<void>;
  DockerSwarmRole(id: string): Promise<"manager" | "worker" | "inactive">;
  DockerSwarmList(
    id: string,
    kind: "services" | "stacks" | "nodes" | "tasks" | "logs" | "resources",
    target: string,
  ): Promise<SwarmRow[]>;
  DockerSwarmAction(
    id: string,
    action:
      "removeService" | "redeploy" | "scale" | "removeStack" | "availability",
    target: string,
    name: string,
    value: string,
  ): Promise<void>;
  StartLogs(
    id: string,
    container: string,
    tail: number,
    timestamps: boolean,
  ): Promise<string>;
  ReadLogs(key: string): Promise<string>;
  StopLogs(key: string): Promise<void>;
  SaveLogs(container: string, text: string): Promise<boolean>;
  ListTunnels(id: string, server: string): Promise<TunnelList>;
  AddTunnel(server: string, config: TunnelConfig): Promise<void>;
  DeleteTunnel(server: string, port: number): Promise<void>;
  StartTunnel(id: string, server: string, config: TunnelConfig): Promise<void>;
  StopTunnel(id: string, port: number): Promise<void>;
  SFTPHome(id: string): Promise<string>;
  SFTPList(id: string, dir: string): Promise<SFTPEntry[]>;
  SFTPCreate(
    id: string,
    dir: string,
    name: string,
    folder: boolean,
  ): Promise<void>;
  SFTPRename(
    id: string,
    dir: string,
    name: string,
    next: string,
  ): Promise<void>;
  SFTPDelete(id: string, dir: string, name: string): Promise<void>;
  SFTPUpload(id: string, dir: string): Promise<string>;
  SFTPDownload(id: string, dir: string, name: string): Promise<string>;
  SFTPUploadBatch(id: string, dir: string): Promise<number>;
  SFTPUploadDrop(id: string, dir: string, token: string): Promise<number>;
  SFTPDownloadBatch(id: string, dir: string, names: string[]): Promise<number>;
  SFTPTasks(id: string): Promise<TransferTask[]>;
  SFTPTaskAction(id: string, key: string, action: string): Promise<void>;
  EditorOpen(id: string, name: string): Promise<EditorDocument>;
  EditorSave(
    id: string,
    name: string,
    text: string,
    version: string,
  ): Promise<EditorDocument>;
  BackupExport(commands: string[], serverIDs: string[]): Promise<boolean>;
  BackupExportEncrypted(
    commands: string[],
    passphrase: string,
    includeKeyFiles: boolean,
    serverIDs: string[],
  ): Promise<boolean>;
  BackupOpenEncrypted(
    passphrase: string,
    commands: string[],
  ): Promise<BackupPreview | null>;
  BackupHistory(): Promise<string[]>;
  BackupOpen(history: string, commands: string[]): Promise<BackupPreview>;
  BackupRestore(
    token: string,
    mode: string,
    commands: string[],
  ): Promise<BackupResult>;
  GatewayStatus(): Promise<GatewayStatus>;
  GatewayDeploy(request: GatewayDeployRequest): Promise<GatewayDeployResult>;
  GatewayConnect(
    url: string,
    adminToken: string,
    fingerprint: string,
    sshHost: string,
    sshPort: number,
  ): Promise<GatewayProfile>;
  GatewayEnroll(serverIDs: string[]): Promise<string[]>;
  GatewayCreateMember(
    name: string,
    serverIDs: string[],
  ): Promise<GatewayMember>;
  GatewayGrant(memberID: string, serverIDs: string[]): Promise<void>;
  GatewayExportAccess(memberID: string): Promise<boolean>;
  GatewayImportAccess(): Promise<Server[]>;
  GatewayExport(passphrase: string): Promise<boolean>;
  GatewayImport(passphrase: string): Promise<Server[]>;
  GatewaySyncServers(): Promise<Server[]>;
  GatewayDisable(memberID: string): Promise<Record<string, unknown>>;
  GatewayDelete(memberID: string): Promise<Record<string, unknown>>;
  GatewayEnable(memberID: string): Promise<void>;
  GatewayRemove(uninstall: boolean): Promise<Server[]>;
  GatewayRemoveDeploy(request: GatewayRemoveDeployRequest): Promise<Server[]>;
}
declare global {
  interface Window {
    go?: { main?: { App?: AppAPI } };
  }
}
export function createClient(resolve: () => AppAPI): AppAPI {
  return new Proxy({} as AppAPI, {
    get(_target, method: keyof AppAPI) {
      return (...args: unknown[]) => {
        const app = resolve();
        const fn = app[method];
        if (typeof fn !== "function")
          return Promise.reject(new Error(`Wails API unavailable: ${method}`));
        return Reflect.apply(fn, app, args) as Promise<unknown>;
      };
    },
  });
}
export const api = createClient(() => {
  const app = globalThis.window?.go?.main?.App;
  if (!app) throw new Error("Wails bridge unavailable");
  return app;
});
