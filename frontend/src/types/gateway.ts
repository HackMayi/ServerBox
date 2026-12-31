export interface GatewayProfile {
  role: string;
  name: string;
  url: string;
  sshHost: string;
  sshPort: number;
  tlsFingerprint: string;
  sshFingerprint: string;
  memberId?: string;
  memberName?: string;
  deployServerId?: string;
  deployDir?: string;
  httpsPort?: number;
  channel?: string;
}
export interface GatewayMember {
  id: string;
  name: string;
  disabled: boolean;
  servers: string[];
}
export interface GatewayTarget {
  id: string;
  name: string;
  group: string;
  host: string;
  user: string;
  port: number;
}
export interface GatewaySession {
  id: string;
  memberId: string;
  serverId: string;
  started: string;
}
export interface GatewayStatus {
  configured: boolean;
  online: boolean;
  profile: GatewayProfile;
  members: GatewayMember[];
  servers: GatewayTarget[];
  sessions: GatewaySession[];
  error?: string;
  appChannel?: string;
}
export interface GatewayDeployRequest {
  serverId: string;
  host?: string;
  port?: number;
  user?: string;
  authMode?: string;
  key?: string;
  secret?: string;
  name: string;
  url: string;
  sshHost: string;
  sshPort: number;
  httpsPort: number;
  dir: string;
}
export interface GatewayDeployResult {
  profile: GatewayProfile;
  steps: string[];
}
export interface GatewayRemoveDeployRequest {
  host: string;
  port: number;
  user: string;
  authMode: string;
  key?: string;
  secret?: string;
}
