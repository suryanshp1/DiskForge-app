import { api } from './api';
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
  NavTab,
  NodeMetadata,
  ScanNode,
  ScanProgress,
  SmartHealthInfo,
  SnapshotInfo,
  SystemDataCategory,
  TrashEvent,
  UnitMode,
  VolumeMetrics,
} from './types';

class DiskForgeStore {
  // Compact reactive UI state
  activeTab = $state<NavTab>('spatial');
  unitMode = $state<UnitMode>('gb');
  scanRoot = $state<string>('');
  vizMode = $state<'sunburst' | 'treemap'>('sunburst');
  colorMode = $state<'tier' | 'category' | 'age'>('tier');

  scanning = $state(false);
  scanProgress = $state<ScanProgress | null>(null);

  loadingDev = $state(false);
  loadingContainers = $state(false);
  loadingSystem = $state(false);
  loadingAI = $state(false);
  loadingDuplicates = $state(false);
  loadingApps = $state(false);
  loadingClutter = $state(false);
  loadingHealth = $state(false);

  volume = $state<VolumeMetrics | null>(null);
  fdaStatus = $state<FdaStatus | null>(null);
  selectedNode = $state<ScanNode | null>(null);
  selectedNodeMeta = $state<NodeMetadata | null>(null);
  breadcrumbs = $state<ScanNode[]>([]);
  commandPaletteOpen = $state(false);
  duplicatesSubTab = $state<'duplicates' | 'apps' | 'clutter'>('clutter');

  // Large collections use $state.raw() to avoid deep JS Proxy overhead
  scanTree = $state.raw<ScanNode | null>(null);
  devCandidates = $state.raw<CleanCandidate[]>([]);
  containers = $state.raw<ContainerRuntimeStatus[]>([]);
  systemCategories = $state.raw<SystemDataCategory[]>([]);
  snapshots = $state.raw<SnapshotInfo[]>([]);
  aiModels = $state.raw<AIModelEntry[]>([]);
  duplicates = $state.raw<DuplicateGroup[]>([]);
  appLeftovers = $state.raw<AppLeftoverGroup[]>([]);
  clutterCandidates = $state.raw<CleanCandidate[]>([]);
  history = $state.raw<HistoryEntry[]>([]);
  growth = $state.raw<DailyGrowthPoint[]>([]);
  smartHealth = $state.raw<SmartHealthInfo | null>(null);

  // Staging cart & manifest modal
  stagedMap = $state<Record<string, CleanCandidate>>({});
  manifestModalOpen = $state(false);
  activeManifest = $state<CleanupManifest | null>(null);
  executingCleanup = $state(false);
  lastExecutionResult = $state<CleanupExecutionResult | null>(null);
  latestTrashEvent = $state<TrashEvent | null>(null);
  toastMessage = $state<string | null>(null);

  stagedList = $derived(Object.values(this.stagedMap));
  stagedBytes = $derived(
    this.stagedList.reduce((acc, item) => acc + (item.trueReclaimableBytes || 0), 0)
  );
  safeQuickCleanCandidates = $derived(
    this.devCandidates.filter((c) => c.riskTier === 'safe' && !c.runningProcess)
  );
  safeQuickCleanBytes = $derived(
    this.safeQuickCleanCandidates.reduce((acc, c) => acc + c.trueReclaimableBytes, 0)
  );

  showToast(msg: string) {
    this.toastMessage = msg;
    setTimeout(() => {
      if (this.toastMessage === msg) this.toastMessage = null;
    }, 4500);
  }

  async init() {
    try {
      const [vol, fda] = await Promise.all([api.getVolumeMetrics('/'), api.checkFdaStatus()]);
      this.volume = vol;
      this.fdaStatus = fda;
      this.updateTrayBadge();
    } catch (e) {
      console.error('init error', e);
    }
    this.loadContainers();
    this.loadGrowthAndHealth();
    this.startScan('');
  }

  updateTrayBadge() {
    if (!this.volume) return;
    const base = this.unitMode === 'gb' ? 1000 : 1024;
    const freeG = (this.volume.physicallyFreeBytes / Math.pow(base, 3)).toFixed(0);
    const suffix = this.unitMode === 'gb' ? 'GB' : 'GiB';
    api.setTrayBadge(`${freeG}${suffix}`).catch(() => {});
  }

  async refreshVolume() {
    this.volume = await api.getVolumeMetrics('/');
    this.updateTrayBadge();
  }

  async startScan(rootPath: string) {
    this.scanning = true;
    this.scanProgress = null;
    try {
      await api.startScan(rootPath || null, (ev) => {
        if (ev.event === 'progress') {
          this.scanProgress = ev.data;
        } else if (ev.event === 'complete') {
          this.scanProgress = ev.data.progress;
          this.scanTree = ev.data.tree;
          this.selectedNode = ev.data.tree;
          this.breadcrumbs = ev.data.tree ? [ev.data.tree] : [];
          this.scanning = false;
          this.refreshVolume();
        }
      });
    } catch (e) {
      this.scanning = false;
      this.showToast(`Scan error: ${e}`);
    }
  }

  async drillInto(node: ScanNode) {
    if (!node.isDir) {
      this.selectedNode = node;
      return;
    }
    try {
      const sub = await api.queryTreeNode(node.path, 2, 48);
      this.scanTree = sub;
      this.selectedNode = sub;
      const existingIdx = this.breadcrumbs.findIndex((b) => b.path === sub.path);
      if (existingIdx >= 0) {
        this.breadcrumbs = this.breadcrumbs.slice(0, existingIdx + 1);
      } else {
        this.breadcrumbs = [...this.breadcrumbs, sub];
      }
    } catch (e) {
      this.selectedNode = node;
    }
  }

  async loadDevToolchains() {
    if (this.loadingDev) return;
    this.loadingDev = true;
    try {
      this.devCandidates = (await api.getDevCandidates()) ?? [];
    } catch (e) {
      this.showToast(`Dev scan error: ${e}`);
    } finally {
      this.loadingDev = false;
    }
  }

  async loadContainers() {
    if (this.loadingContainers) return;
    this.loadingContainers = true;
    try {
      this.containers = (await api.getContainers()) ?? [];
    } finally {
      this.loadingContainers = false;
    }
  }

  async loadSystemData() {
    if (this.loadingSystem) return;
    this.loadingSystem = true;
    try {
      const [cats, snaps] = await Promise.all([api.getSystemData(), api.getSnapshots()]);
      this.systemCategories = (cats ?? []).map((c) => ({ ...c, items: c.items ?? [] }));
      this.snapshots = snaps ?? [];
    } finally {
      this.loadingSystem = false;
    }
  }

  async loadAIModels() {
    if (this.loadingAI) return;
    this.loadingAI = true;
    try {
      this.aiModels = (await api.getAIModels()) ?? [];
    } finally {
      this.loadingAI = false;
    }
  }

  async loadDuplicates() {
    if (this.loadingDuplicates) return;
    this.loadingDuplicates = true;
    try {
      this.duplicates = (await api.findDuplicates([], 1048576)) ?? [];
    } finally {
      this.loadingDuplicates = false;
    }
  }

  async loadAppLeftovers() {
    if (this.loadingApps) return;
    this.loadingApps = true;
    try {
      this.appLeftovers = (await api.getAppLeftovers()) ?? [];
    } finally {
      this.loadingApps = false;
    }
  }

  async loadClutterCandidates() {
    if (this.loadingClutter) return;
    this.loadingClutter = true;
    try {
      this.clutterCandidates = (await api.getClutterCandidates(7)) ?? [];
    } catch (e) {
      this.showToast(`Clutter scan error: ${e}`);
    } finally {
      this.loadingClutter = false;
    }
  }

  async selectNode(node: ScanNode | null) {
    this.selectedNode = node;
    this.selectedNodeMeta = null;
    if (!node || node.isAggregate || node.isDataless || !node.path) {
      return;
    }
    const targetPath = node.path;
    try {
      const meta = await api.getNodeMetadata(targetPath);
      if (this.selectedNode?.path === targetPath) {
        this.selectedNodeMeta = meta;
      }
    } catch {
      // Ignore metadata lookup errors on transient/protected paths
    }
  }

  async loadGrowthAndHealth() {
    if (this.loadingHealth) return;
    this.loadingHealth = true;
    try {
      const [gh, hist] = await Promise.all([api.getGrowthAndHealth(), api.getHistory()]);
      this.growth = gh.growth ?? [];
      this.smartHealth = gh.smart ?? null;
      this.history = hist ?? [];
    } finally {
      this.loadingHealth = false;
    }
  }

  stageCandidate(c: CleanCandidate) {
    if (c.riskTier === 'protected') {
      this.showToast('Protected item blocked by DiskForge Deny-List.');
      return;
    }
    this.stagedMap = { ...this.stagedMap, [c.id]: c };
  }

  unstageCandidate(id: string) {
    const copy = { ...this.stagedMap };
    delete copy[id];
    this.stagedMap = copy;
  }

  toggleStage(c: CleanCandidate) {
    if (this.stagedMap[c.id]) {
      this.unstageCandidate(c.id);
    } else {
      this.stageCandidate(c);
    }
  }

  stageNode(node: ScanNode) {
    if (node.riskTier === 'protected') {
      this.showToast('Protected system/credential path cannot be staged.');
      return;
    }
    if (node.isAggregate || node.category === 'Aggregated Small Items') {
      this.showToast('Aggregated bucket cannot be staged directly; reveal parent folder in Finder.');
      return;
    }
    this.stageCandidate({
      id: `node-${node.id}`,
      module: 'spatial',
      title: node.name,
      path: node.path,
      logicalBytes: node.logicalBytes,
      trueReclaimableBytes: node.trueReclaimableBytes,
      riskTier: node.riskTier,
      rebuildNote: node.rebuildNote,
      actionType: 'trash',
      lastUsedUnix: node.mtimeUnix,
      staleDays: 0,
    });
  }

  clearStaged() {
    this.stagedMap = {};
  }

  private pruneRemovedIds(ids: Set<string>) {
    if (ids.size === 0) return;

    const nextStaged = { ...this.stagedMap };
    for (const id of ids) {
      delete nextStaged[id];
    }
    this.stagedMap = nextStaged;

    if (this.devCandidates.length > 0) {
      this.devCandidates = this.devCandidates.filter((c) => !ids.has(c.id));
    }
    if (this.clutterCandidates.length > 0) {
      this.clutterCandidates = this.clutterCandidates.filter((c) => !ids.has(c.id));
    }
    if (this.aiModels.length > 0) {
      this.aiModels = this.aiModels.filter((m) => !ids.has(m.id));
    }
    if (this.systemCategories.length > 0) {
      this.systemCategories = this.systemCategories
        .map((cat) => {
          const items = cat.items.filter((it) => !ids.has(it.id));
          if (items.length === cat.items.length) return cat;
          return {
            ...cat,
            items,
            itemCount: items.length,
            physicalBytes: items.reduce((acc, it) => acc + it.trueReclaimableBytes, 0),
          };
        })
        .filter((cat) => cat.items.length > 0);
    }
    if (this.appLeftovers.length > 0) {
      this.appLeftovers = this.appLeftovers
        .map((grp) => {
          const items = grp.items.filter((it) => !ids.has(it.id));
          if (items.length === grp.items.length) return grp;
          return {
            ...grp,
            items,
            totalBytes: items.reduce((acc, it) => acc + it.trueReclaimableBytes, 0),
          };
        })
        .filter((grp) => grp.items.length > 0);
    }
  }

  async openPreviewManifest(customItems?: CleanCandidate[]) {
    const items = customItems ?? this.stagedList;
    if (items.length === 0) return;
    this.lastExecutionResult = null;
    const mf = await api.previewCleanup(items);
    if (!mf.items || mf.items.length === 0) {
      this.pruneRemovedIds(new Set(items.map((i) => i.id)));
      this.showToast('Selected items are already removed from disk or protected.');
      return;
    }
    this.activeManifest = mf;
    this.manifestModalOpen = true;
  }

  async executeManifest(confirmDanger: boolean) {
    if (!this.activeManifest) return;
    this.executingCleanup = true;
    try {
      const res = await api.executeCleanupManifest(this.activeManifest, confirmDanger);
      this.lastExecutionResult = res;
      const executedIds = new Set(res.executedLogIds ?? []);
      this.pruneRemovedIds(executedIds);
      await this.refreshVolume();
      this.loadGrowthAndHealth();
      if (executedIds.size > 0 && (this.activeTab === 'devtools' || this.devCandidates.length > 0)) {
        this.loadDevToolchains();
      }
    } catch (e) {
      this.showToast(`Execution error: ${e}`);
    } finally {
      this.executingCleanup = false;
    }
  }
}

export const dfStore = new DiskForgeStore();
