import { Channel, invoke } from '@tauri-apps/api/core';
import type {
  AIModelEntry,
  AppLeftoverGroup,
  CleanCandidate,
  CleanupExecutionResult,
  CleanupManifest,
  ContainerRuntimeStatus,
  DailyGrowthPoint,
  DuplicateGroup,
  FdaStatus,
  HistoryEntry,
  NodeMetadata,
  ScanNode,
  ScanProgress,
  SmartHealthInfo,
  SnapshotInfo,
  SystemDataCategory,
  VolumeMetrics,
} from './types';

export type ScanChannelEvent =
  | { event: 'progress'; data: ScanProgress }
  | { event: 'complete'; data: { progress: ScanProgress; tree: ScanNode } };

export const api = {
  getVolumeMetrics(path = '/'): Promise<VolumeMetrics> {
    return invoke('get_volume_metrics', { path });
  },

  startScan(rootPath: string | null, onEvent: (ev: ScanChannelEvent) => void): Promise<{ scanId: string; rootPath: string }> {
    const channel = new Channel<ScanChannelEvent>();
    channel.onmessage = onEvent;
    return invoke('start_scan', { rootPath, onEvent: channel });
  },

  cancelScan(): Promise<{ cancelled: boolean }> {
    return invoke('cancel_scan');
  },

  queryTreeNode(path: string, depth = 2, maxChildren = 48): Promise<ScanNode> {
    return invoke('query_tree_node', { path, depth, maxChildren });
  },

  getDevCandidates(): Promise<CleanCandidate[]> {
    return invoke('get_dev_candidates');
  },

  getContainers(): Promise<ContainerRuntimeStatus[]> {
    return invoke('get_containers');
  },

  getSystemData(): Promise<SystemDataCategory[]> {
    return invoke('get_system_data');
  },

  getSnapshots(): Promise<SnapshotInfo[]> {
    return invoke('get_snapshots');
  },

  getAIModels(): Promise<AIModelEntry[]> {
    return invoke('get_ai_models');
  },

  getAppLeftovers(): Promise<AppLeftoverGroup[]> {
    return invoke('get_app_leftovers');
  },

  getClutterCandidates(minAgeDays = 7): Promise<CleanCandidate[]> {
    return invoke('get_clutter_candidates', { minAgeDays });
  },

  getNodeMetadata(path: string): Promise<NodeMetadata> {
    return invoke('get_node_metadata', { path });
  },

  findDuplicates(roots: string[] = [], minSizeBytes = 1048576): Promise<DuplicateGroup[]> {
    return invoke('find_duplicates', { roots, minSizeBytes });
  },

  replaceWithClone(canonicalPath: string, targetPath: string): Promise<{ ok: boolean; reclaimedBytes: number }> {
    return invoke('replace_with_clone', { canonicalPath, targetPath });
  },

  previewCleanup(items: CleanCandidate[]): Promise<CleanupManifest> {
    return invoke('preview_cleanup', { items });
  },

  executeCleanupManifest(manifest: CleanupManifest, confirmDanger: boolean): Promise<CleanupExecutionResult> {
    return invoke('execute_cleanup_manifest', { manifest, confirmDanger });
  },

  getHistory(): Promise<HistoryEntry[]> {
    return invoke('get_history');
  },

  getGrowthAndHealth(): Promise<{ growth: DailyGrowthPoint[]; smart: SmartHealthInfo }> {
    return invoke('get_growth_and_health');
  },

  checkFdaStatus(): Promise<FdaStatus> {
    return invoke('check_fda_status');
  },

  openFdaSettings(): Promise<void> {
    return invoke('open_fda_settings');
  },

  revealInFinder(path: string): Promise<void> {
    return invoke('reveal_in_finder', { path });
  },

  quickLookPreview(path: string): Promise<void> {
    return invoke('quick_look_preview', { path });
  },

  quitAppProcess(appName: string): Promise<void> {
    return invoke('quit_app_process', { appName });
  },

  openDashboardFromHud(): Promise<void> {
    return invoke('open_dashboard_from_hud');
  },

  setTrayBadge(label: string): Promise<void> {
    return invoke('set_tray_badge', { label });
  },
};
