export type RiskTier = 'safe' | 'review' | 'danger' | 'protected';

export type UnitMode = 'gb' | 'gib';

export type NavTab =
  | 'spatial'
  | 'system'
  | 'devtools'
  | 'ai'
  | 'duplicates'
  | 'velocity';

export interface VolumeMetrics {
  volumePath: string;
  volumeName: string;
  filesystem: string;
  totalBytes: number;
  physicallyFreeBytes: number;
  availableBytes: number;
  purgeableBytes: number;
  usedBytes: number;
  hiddenBytes: number;
  reclaimableSafeBytes: number;
  reclaimableReviewBytes: number;
  freePercent: number;
  wearWarning: boolean;
  criticalSpaceAlert: boolean;
  purgeableDivergenceAlert: boolean;
}

export interface ScanNode {
  id: string;
  name: string;
  path: string;
  parentPath: string;
  isDir: boolean;
  logicalBytes: number;
  physicalBytes: number;
  trueReclaimableBytes: number;
  cloneCount: number;
  hardlinkCount: number;
  mtimeUnix: number;
  isDataless: boolean;
  isFirmlink: boolean;
  isAggregate?: boolean;
  riskTier: RiskTier;
  category: string;
  rebuildNote: string;
  childCount: number;
  children?: ScanNode[];
}

export interface ScanDelta {
  path: string;
  name: string;
  physicalBytes: number;
  logicalBytes: number;
  childCount: number;
}

export interface ScanProgress {
  scanId: string;
  rootPath: string;
  scannedFiles: number;
  scannedDirs: number;
  logicalBytes: number;
  physicalBytes: number;
  skippedDataless: number;
  skippedFirmlinks: number;
  elapsedMs: number;
  done: boolean;
  error?: string;
  topDeltas?: ScanDelta[];
}

export interface CleanCandidate {
  id: string;
  module: string;
  title: string;
  path: string;
  logicalBytes: number;
  trueReclaimableBytes: number;
  riskTier: RiskTier;
  rebuildNote: string;
  actionType: 'trash' | 'cli' | 'clone_dedup' | 'snapshot_thin' | 'hibernate';
  commands?: string[];
  runningProcess?: string;
  lastUsedUnix: number;
  staleDays: number;
  metadata?: Record<string, string>;
}

export interface ContainerRuntimeStatus {
  runtime: string;
  displayName: string;
  installed: boolean;
  running: boolean;
  socketPath: string;
  diskImagePath: string;
  apparentCapBytes: number;
  physicalHostBytes: number;
  internalEngineBytes: number;
  slackBytes: number;
  imagesCount: number;
  stoppedContainers: number;
  volumesBytes: number;
  buildCacheBytes: number;
  defaultReservedSpace?: string;
  compactSupported: boolean;
  compactCommands?: string[];
  pruneSafeCommands?: string[];
  notes: string;
}

export interface SystemDataCategory {
  id: string;
  title: string;
  description: string;
  physicalBytes: number;
  logicalBytes: number;
  itemCount: number;
  riskTier: RiskTier;
  items: CleanCandidate[];
}

export interface SnapshotInfo {
  name: string;
  timestamp: string;
  provider: string;
  estimatedSize: number;
  thinCommand: string;
  needsPriv: boolean;
}

export interface AIModelEntry {
  id: string;
  provider: string;
  name: string;
  path: string;
  physicalBytes: number;
  lastUsedUnix: number;
  sharedBlobs: boolean;
  riskTier: RiskTier;
  removeCommand?: string;
  rebuildNote: string;
}

export interface DuplicateFile {
  path: string;
  fileId: number;
  cloneId: number;
  mtimeUnix: number;
  isDataless: boolean;
}

export interface DuplicateGroup {
  id: string;
  hash: string;
  fileSize: number;
  trueReclaimableBytes: number;
  alreadyCloned: boolean;
  sameVolume: boolean;
  files: DuplicateFile[];
}

export interface AppLeftoverGroup {
  id: string;
  appName: string;
  bundleId: string;
  installed: boolean;
  totalBytes: number;
  matchReason: string;
  items: CleanCandidate[];
}

export interface CleanupManifestItem {
  id: string;
  title: string;
  path: string;
  actionType: string;
  commands?: string[];
  trueReclaimableBytes: number;
  riskTier: RiskTier;
  rebuildNote: string;
  blockedByProcess?: string;
}

export interface CleanupManifest {
  items: CleanupManifestItem[];
  totalReclaimable: number;
  hasDangerItems: boolean;
  hasBlockedItems: boolean;
  requiresConfirm: boolean;
}

export interface CleanupExecutionResult {
  succeeded: number;
  failed: number;
  preFreeBytes: number;
  postFreeBytes: number;
  reclaimedBytes: number;
  errors?: string[];
  executedLogIds?: string[];
}

export interface HistoryEntry {
  id: number;
  timestampUnix: number;
  module: string;
  title: string;
  path: string;
  actionType: string;
  reclaimedBytes: number;
  preFreeBytes: number;
  postFreeBytes: number;
  riskTier: string;
  restorable: boolean;
}

export interface DailyGrowthPoint {
  dateStr: string;
  usedBytes: number;
  freeBytes: number;
  purgeableBytes: number;
  deltaBytes: number;
}

export interface SmartHealthInfo {
  deviceIdentifier: string;
  modelName: string;
  protocol: string;
  smartStatus: string;
  wearUsedPercent: number;
  temperatureC: number;
  powerOnHours: number;
  dataUnitsWritten: string;
  trimEnabled: boolean;
  daysUntilFull: number;
  weeklyGrowthBytes: number;
}

export interface FdaStatus {
  granted: boolean;
  probePath: string;
  note: string;
}

export interface TrashEvent {
  appName: string;
  appPath: string;
  timestampUnix: number;
  leftoverBytes: number;
  leftoverCount: number;
}

export interface DownloadProvenance {
  agent?: string;
  originUrl?: string;
  originHost?: string;
  sourceLabel?: string;
}

export interface NodeMetadata {
  path: string;
  provenance: DownloadProvenance;
}
