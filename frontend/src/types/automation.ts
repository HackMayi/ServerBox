export interface HistoryRule {
  ID: string;
  Target: OperationTarget;
  IntervalSeconds: number;
  RetentionDays: number;
  Enabled: boolean;
}
export interface HistoryPoint {
  RuleID: string;
  At: number;
  Missing: string;
  Load: number[];
  MemoryTotal: number;
  MemoryAvailable: number;
  Disk: number[];
  CPU: number[];
}
export interface HistoryPage {
  Points: HistoryPoint[];
  Before: number;
  HasMore: boolean;
  Notice: string;
}
export interface OperationScript {
  ID: string;
  Name: string;
  Body: string;
  Builtin?: boolean;
}
export interface OperationTarget {
  SessionID: string;
  ServerID: string;
  Name: string;
  Host: string;
  User: string;
  Port: number;
}
export interface OperationRequest {
  Targets: OperationTarget[];
  Name: string;
  Body: string;
  TimeoutSeconds: number;
}
export interface OperationCheck {
  Target: OperationTarget;
  Error: string;
}
export interface OperationPreview extends OperationRequest {
  Token: string;
  ExpiresAt: number;
  Failures?: OperationCheck[];
}
export interface OperationResult {
  Target: OperationTarget;
  State: string;
  Output: string;
  Error: string;
  StartedAt: number;
  FinishedAt: number;
}
export interface OperationTask {
  ID: string;
  Name: string;
  Body: string;
  CreatedAt: number;
  State: string;
  Results: OperationResult[];
}
