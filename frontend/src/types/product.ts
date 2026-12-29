export interface ProductPreferences {
  autoCheckUpdates: boolean;
}
export interface ProductStatus {
  version: string;
  workspace: string;
  independent: boolean;
  development: boolean;
  dataDir: string;
  preferences: ProductPreferences;
  activeSSH: number;
  pending?: ProductPending | null;
}
export interface ProductUpdate {
  version: string;
  available: boolean;
  asset: string;
  size: number;
  manualInstall: boolean;
}
export interface ProductDownload {
  directory: string;
  archive: string;
  installer: string;
  manualInstall: boolean;
}
export interface ProductPending extends ProductDownload {
  version: string;
}
