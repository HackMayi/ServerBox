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
