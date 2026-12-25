import { api } from "../../bridge/client.ts";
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
  Load: number[] | null;
  MemoryTotal: number;
  MemoryAvailable: number;
  Disk: number[] | null;
  CPU: number[] | null;
}
export interface HistoryPage {
  Points: HistoryPoint[];
  Before: number;
  HasMore: boolean;
  Notice: string;
}
export interface AutomationAPI {
  OperationScripts(): Promise<OperationScript[]>;
  SaveOperationScript(script: OperationScript): Promise<OperationScript>;
  DeleteOperationScript(id: string): Promise<void>;
  PrepareOperation(request: OperationRequest): Promise<OperationPreview>;
  StartOperation(token: string, confirmed: boolean): Promise<string>;
  OperationTasks(): Promise<OperationTask[]>;
  CancelOperation(id: string): Promise<void>;
  HistoryRules(): Promise<HistoryRule[]>;
  SaveHistoryRule(rule: HistoryRule): Promise<HistoryRule>;
  DeleteHistoryRule(id: string): Promise<void>;
  ReadHistory(
    ruleID: string,
    before: number,
    limit: number,
  ): Promise<HistoryPage>;
  StartOperations(): Promise<void>;
}
export const automationApi = api as unknown as AutomationAPI;
