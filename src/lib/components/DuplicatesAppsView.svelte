<script lang="ts">
  import { Check, Copy, CopyCheck, Eye, FolderOpen, Globe, Link2, PackageOpen, Plus, RefreshCw, Trash2 } from '@lucide/svelte';
  import { dfStore } from '../state.svelte';
  import { api } from '../api';
  import { formatBytes, formatRelativeAge, tierMeta } from '../format';
  import type { DuplicateGroup } from '../types';

  let subTab = $derived(dfStore.duplicatesSubTab);
  let cloningId = $state<string | null>(null);
  let clutterFilter = $state<'all' | 'installer' | 'screenshot' | 'large-download'>('all');
  let sourceFilter = $state<string>('all');
  let unit = $derived(dfStore.unitMode);

  let totalDuplicateReclaim = $derived(
    dfStore.duplicates.reduce((acc, g) => acc + (g.alreadyCloned ? 0 : g.trueReclaimableBytes), 0)
  );

  let clutterSources = $derived.by(() => {
    const counts = new Map<string, number>();
    for (const c of dfStore.clutterCandidates) {
      const src = c.metadata?.sourceLabel;
      if (src) counts.set(src, (counts.get(src) ?? 0) + 1);
    }
    return [...counts.entries()].sort((a, b) => b[1] - a[1]).slice(0, 6).map(([s]) => s);
  });

  let filteredClutter = $derived.by(() => {
    return dfStore.clutterCandidates.filter((c) => {
      if (clutterFilter !== 'all' && c.metadata?.clutterType !== clutterFilter) return false;
      if (sourceFilter !== 'all' && c.metadata?.sourceLabel !== sourceFilter) return false;
      return true;
    });
  });

  let totalClutterReclaim = $derived(
    filteredClutter.reduce((acc, c) => acc + c.trueReclaimableBytes, 0)
  );

  let safeInstallers = $derived(
    dfStore.clutterCandidates.filter((c) => c.riskTier === 'safe')
  );

  function stageSafeInstallers() {
    for (const item of safeInstallers) {
      dfStore.stageCandidate(item);
    }
    if (safeInstallers.length > 0) {
      dfStore.showToast(`Staged ${safeInstallers.length} stale installer(s) for Trash.`);
    }
  }

  function switchSubTab(next: 'clutter' | 'duplicates' | 'apps') {
    dfStore.duplicatesSubTab = next;
    if (next === 'clutter' && dfStore.clutterCandidates.length === 0) dfStore.loadClutterCandidates();
    if (next === 'duplicates' && dfStore.duplicates.length === 0) dfStore.loadDuplicates();
    if (next === 'apps' && dfStore.appLeftovers.length === 0) dfStore.loadAppLeftovers();
  }

  async function replaceWithClone(grp: DuplicateGroup) {
    if (grp.files.length < 2) return;
    cloningId = grp.id;
    try {
      const canonical = grp.files[0].path;
      for (let i = 1; i < grp.files.length; i++) {
        await api.replaceWithClone(canonical, grp.files[i].path);
      }
      dfStore.showToast(`APFS clonefile deduplicated ${grp.files.length - 1} file(s) without removing any paths.`);
      await dfStore.loadDuplicates();
      await dfStore.refreshVolume();
    } catch (e) {
      dfStore.showToast(`Clone deduplication error: ${e}`);
    } finally {
      cloningId = null;
    }
  }
</script>

<div class="p-5 space-y-5 overflow-y-auto flex-1">
  <!-- Header & Sub-Tabs -->
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div role="tablist" aria-label="Duplicates, clutter, and apps mode" class="inline-flex rounded-lg bg-[#111318] p-1 border border-white/[0.08]">
      <button
        type="button"
        role="tab"
        aria-selected={subTab === 'clutter'}
        onclick={() => switchSubTab('clutter')}
        class="flex items-center gap-1.5 px-3 py-1.5 rounded-md text-[12.5px] font-medium transition-colors
          {subTab === 'clutter' ? 'bg-[#1b1f27] text-[#34d399]' : 'text-[#a1aab8] hover:text-[#f1f5f9]'}"
      >
        <PackageOpen size={14} aria-hidden="true" />
        <span>Downloads & Clutter</span>
      </button>
      <button
        type="button"
        role="tab"
        aria-selected={subTab === 'duplicates'}
        onclick={() => switchSubTab('duplicates')}
        class="flex items-center gap-1.5 px-3 py-1.5 rounded-md text-[12.5px] font-medium transition-colors
          {subTab === 'duplicates' ? 'bg-[#1b1f27] text-[#34d399]' : 'text-[#a1aab8] hover:text-[#f1f5f9]'}"
      >
        <CopyCheck size={14} aria-hidden="true" />
        <span>APFS Clone-Aware Duplicates</span>
      </button>
      <button
        type="button"
        role="tab"
        aria-selected={subTab === 'apps'}
        onclick={() => switchSubTab('apps')}
        class="flex items-center gap-1.5 px-3 py-1.5 rounded-md text-[12.5px] font-medium transition-colors
          {subTab === 'apps' ? 'bg-[#1b1f27] text-[#34d399]' : 'text-[#a1aab8] hover:text-[#f1f5f9]'}"
      >
        <Trash2 size={14} aria-hidden="true" />
        <span>Smart App Uninstaller & Sentinel</span>
      </button>
    </div>

    <div class="flex items-center gap-3">
      {#if subTab === 'clutter' && totalClutterReclaim > 0}
        <span class="mono text-[12px] font-semibold text-[#34d399]">
          {formatBytes(totalClutterReclaim, unit)} reclaimable
        </span>
      {:else if subTab === 'duplicates' && totalDuplicateReclaim > 0}
        <span class="mono text-[12px] font-semibold text-[#34d399]">
          {formatBytes(totalDuplicateReclaim, unit)} reclaimable
        </span>
      {/if}
      <button
        type="button"
        onclick={() =>
          subTab === 'clutter'
            ? dfStore.loadClutterCandidates()
            : subTab === 'duplicates'
              ? dfStore.loadDuplicates()
              : dfStore.loadAppLeftovers()
        }
        disabled={dfStore.loadingClutter || dfStore.loadingDuplicates || dfStore.loadingApps}
        class="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-[12px] font-semibold transition-colors
          bg-[#34d399] text-[#090b0e] hover:bg-[#4adeaa]"
      >
        <RefreshCw
          size={13}
          aria-hidden="true"
          class={dfStore.loadingClutter || dfStore.loadingDuplicates || dfStore.loadingApps ? 'animate-spin' : ''}
        />
        <span>
          {subTab === 'clutter'
            ? 'Scan Downloads & Clutter'
            : subTab === 'duplicates'
              ? 'Scan User Duplicates'
              : 'Scan Orphaned App Data'}
        </span>
      </button>
    </div>
  </div>

  <!-- Live FSEvents Trash Sentinel Banner -->
  {#if dfStore.latestTrashEvent}
    <div class="panel p-3.5 border-l-2 border-l-[#60a5fa] bg-[#60a5fa]/10 flex items-center justify-between gap-3">
      <div class="text-[12.5px] text-[#dbeafe]">
        <strong>Trash Sentinel Alert:</strong> <code>{dfStore.latestTrashEvent.appName}.app</code> was moved to Trash.
        Found {dfStore.latestTrashEvent.leftoverCount} orphaned items ({formatBytes(dfStore.latestTrashEvent.leftoverBytes, unit)}).
      </div>
      <button
        type="button"
        onclick={() => switchSubTab('apps')}
        class="mono text-[11px] font-medium px-2.5 py-1 rounded-md bg-[#60a5fa]/20 hover:bg-[#60a5fa]/30 text-[#f1f5f9] shrink-0 transition-colors"
      >
        Review Leftovers
      </button>
    </div>
  {/if}

  {#if subTab === 'clutter'}
    <!-- Clutter Filter & Provenance Bar -->
    <div class="flex flex-wrap items-center justify-between gap-2.5">
      <div class="flex flex-wrap items-center gap-1.5">
        {#each [
          { id: 'all', label: 'All Clutter' },
          { id: 'installer', label: 'Installers (.dmg/.pkg)' },
          { id: 'screenshot', label: 'Old Screenshots' },
          { id: 'large-download', label: 'Large Downloads' },
        ] as chip (chip.id)}
          <button
            type="button"
            onclick={() => (clutterFilter = chip.id as typeof clutterFilter)}
            class="px-2.5 py-1 rounded-md text-[11.5px] font-medium border transition-colors
              {clutterFilter === chip.id
                ? 'bg-[#1b1f27] text-[#34d399] border-[#34d399]/35'
                : 'bg-[#111318] text-[#a1aab8] border-white/[0.08] hover:text-[#f1f5f9]'}"
          >
            {chip.label}
          </button>
        {/each}

        {#if clutterSources.length > 0}
          <span class="text-[#7c8798] text-[11px] mx-1">From:</span>
          <button
            type="button"
            onclick={() => (sourceFilter = 'all')}
            class="mono px-2 py-0.5 rounded text-[11px] border transition-colors
              {sourceFilter === 'all'
                ? 'bg-[#60a5fa]/15 text-[#60a5fa] border-[#60a5fa]/35'
                : 'bg-[#111318] text-[#7c8798] border-white/[0.08] hover:text-[#f1f5f9]'}"
          >
            Any
          </button>
          {#each clutterSources as src (src)}
            <button
              type="button"
              onclick={() => (sourceFilter = sourceFilter === src ? 'all' : src)}
              class="mono inline-flex items-center gap-1 px-2 py-0.5 rounded text-[11px] border transition-colors
                {sourceFilter === src
                  ? 'bg-[#60a5fa]/15 text-[#60a5fa] border-[#60a5fa]/35'
                  : 'bg-[#111318] text-[#a1aab8] border-white/[0.08] hover:text-[#f1f5f9]'}"
            >
              <Globe size={10} aria-hidden="true" />
              <span>{src}</span>
            </button>
          {/each}
        {/if}
      </div>

      {#if safeInstallers.length > 0}
        <button
          type="button"
          onclick={stageSafeInstallers}
          class="px-2.5 py-1 rounded-md text-[11.5px] font-medium bg-[#34d399]/15 text-[#34d399] border border-[#34d399]/35 hover:bg-[#34d399]/25 transition-colors"
        >
          Stage {safeInstallers.length} Safe Installer{safeInstallers.length === 1 ? '' : 's'}
        </button>
      {/if}
    </div>

    {#if dfStore.loadingClutter}
      <div class="panel p-4 space-y-3" aria-busy="true">
        {#each [1, 2, 3] as _}
          <div class="skeleton h-14 w-full"></div>
        {/each}
      </div>
    {:else if filteredClutter.length === 0}
      <div class="panel p-8 text-center text-[#7c8798] text-[12.5px]">
        No stale installers (.dmg/.pkg/.iso), 30d+ screenshots, or forgotten large downloads matched.
      </div>
    {:else}
      <div class="panel divide-y divide-white/[0.045] overflow-hidden">
        {#each filteredClutter as item (item.id)}
          {@const tm = tierMeta(item.riskTier)}
          {@const staged = Boolean(dfStore.stagedMap[item.id])}
          <div class="px-4 py-3 flex items-center justify-between gap-3 text-[12.5px] hover:bg-white/[0.025] transition-colors">
            <div class="min-w-0 flex-1">
              <div class="flex flex-wrap items-center gap-2">
                <span class="font-medium text-[#f1f5f9] truncate">{item.title}</span>
                <span
                  class="mono text-[10px] font-medium px-1.5 py-0.5 rounded border"
                  style="color: {tm.color}; background: {tm.bg}; border-color: {tm.border};"
                >
                  {tm.label}
                </span>
                {#if item.metadata?.sourceLabel}
                  <span class="mono inline-flex items-center gap-1 text-[10.5px] px-1.5 py-0.5 rounded bg-[#60a5fa]/12 text-[#60a5fa] border border-[#60a5fa]/25">
                    <Globe size={10} aria-hidden="true" />
                    <span>{item.metadata.sourceLabel}</span>
                  </span>
                {/if}
                {#if item.metadata?.sourceAgent && item.metadata.sourceAgent !== item.metadata.sourceLabel}
                  <span class="mono text-[10.5px] text-[#7c8798]">via {item.metadata.sourceAgent}</span>
                {/if}
              </div>
              <div class="mono text-[11px] text-[#7c8798] truncate mt-0.5">{item.path}</div>
              <div class="text-[11.5px] text-[#a1aab8] mt-0.5">{item.rebuildNote}</div>
            </div>

            <div class="flex items-center gap-1.5 shrink-0">
              <span class="mono text-[12.5px] font-semibold text-[#f1f5f9] mr-1.5">
                {formatBytes(item.trueReclaimableBytes, unit)}
              </span>
              <button
                type="button"
                onclick={() => api.quickLookPreview(item.path)}
                aria-label={`Quick Look ${item.title}`}
                title="Quick Look Preview"
                class="p-1.5 rounded-md bg-white/[0.04] border border-white/[0.08] text-[#a1aab8] hover:text-[#f1f5f9]"
              >
                <Eye size={13} aria-hidden="true" />
              </button>
              <button
                type="button"
                onclick={() => api.revealInFinder(item.path)}
                aria-label={`Reveal ${item.title} in Finder`}
                title="Reveal in Finder"
                class="p-1.5 rounded-md bg-white/[0.04] border border-white/[0.08] text-[#a1aab8] hover:text-[#f1f5f9]"
              >
                <FolderOpen size={13} aria-hidden="true" />
              </button>
              <button
                type="button"
                onclick={() => dfStore.toggleStage(item)}
                class="inline-flex items-center gap-1 px-2.5 py-1 rounded-md text-[11.5px] font-medium border transition-colors
                  {staged
                    ? 'bg-[#34d399]/15 text-[#34d399] border-[#34d399]/35'
                    : 'bg-[#1b1f27] text-[#f1f5f9] border-white/[0.1] hover:bg-[#222732]'}"
              >
                {#if staged}
                  <Check size={12} aria-hidden="true" />
                  <span>Staged</span>
                {:else}
                  <Plus size={12} aria-hidden="true" />
                  <span>Stage</span>
                {/if}
              </button>
            </div>
          </div>
        {/each}
      </div>
    {/if}
  {:else if subTab === 'duplicates'}
    {#if dfStore.loadingDuplicates}
      <div class="panel p-4 space-y-3" aria-busy="true">
        {#each [1, 2, 3] as _}
          <div class="skeleton h-16 w-full"></div>
        {/each}
      </div>
    {:else if dfStore.duplicates.length === 0}
      <div class="panel p-8 text-center text-[#7c8798] text-[12.5px]">
        Click "Scan User Duplicates" to find identical files (&gt;1 MB) and detect existing APFS clones.
      </div>
    {:else}
      <div class="space-y-3">
        {#each dfStore.duplicates as grp (grp.id)}
          <div class="panel overflow-hidden">
            <div class="px-4 py-2.5 bg-[#111318] border-b border-white/[0.065] flex flex-wrap items-center justify-between gap-2">
              <div class="flex items-center gap-2.5">
                <Copy size={14} aria-hidden="true" class="text-[#60a5fa]" />
                <span class="mono text-[12.5px] font-semibold text-[#f1f5f9]">
                  {formatBytes(grp.fileSize, unit)} × {grp.files.length} copies
                </span>
                {#if grp.alreadyCloned}
                  <span class="mono text-[10.5px] px-2 py-0.5 rounded bg-[#60a5fa]/15 text-[#60a5fa] border border-[#60a5fa]/30">
                    APFS Cloned · 0 B Reclaimable
                  </span>
                {:else}
                  <span class="mono text-[10.5px] px-2 py-0.5 rounded bg-[#34d399]/15 text-[#34d399] border border-[#34d399]/30">
                    Reclaimable: {formatBytes(grp.trueReclaimableBytes, unit)}
                  </span>
                {/if}
              </div>

              {#if !grp.alreadyCloned && grp.sameVolume}
                <button
                  type="button"
                  onclick={() => replaceWithClone(grp)}
                  disabled={cloningId === grp.id}
                  class="flex items-center gap-1.5 px-2.5 py-1 rounded-md text-[11.5px] font-medium transition-colors
                    bg-[#34d399]/15 text-[#34d399] border border-[#34d399]/35 hover:bg-[#34d399]/25"
                >
                  <Link2 size={12} aria-hidden="true" />
                  <span>{cloningId === grp.id ? 'Cloning…' : 'Deduplicate with APFS Clone'}</span>
                </button>
              {/if}
            </div>

            <div class="divide-y divide-white/[0.045]">
              {#each grp.files as f, idx (f.path)}
                {@const candId = `dup-${grp.id}-${idx}`}
                {@const staged = Boolean(dfStore.stagedMap[candId])}
                <div class="px-4 py-2.5 flex items-center justify-between gap-3 text-[12px] hover:bg-white/[0.02]">
                  <div class="min-w-0 flex-1">
                    <div class="mono text-[#f1f5f9] truncate">{f.path}</div>
                    <div class="mono text-[10.5px] text-[#7c8798] mt-0.5">
                      Modified {formatRelativeAge(f.mtimeUnix)} · inode {f.fileId}
                      {#if idx === 0}· <span class="text-[#34d399] font-medium">Canonical</span>{/if}
                    </div>
                  </div>
                  <div class="flex items-center gap-1.5 shrink-0">
                    <button
                      type="button"
                      onclick={() => api.revealInFinder(f.path)}
                      aria-label={`Reveal ${f.path} in Finder`}
                      title="Reveal in Finder"
                      class="p-1.5 rounded-md bg-white/[0.04] border border-white/[0.08] text-[#a1aab8] hover:text-[#f1f5f9]"
                    >
                      <FolderOpen size={12} aria-hidden="true" />
                    </button>
                    {#if idx > 0 && !grp.alreadyCloned}
                      <button
                        type="button"
                        onclick={() =>
                          dfStore.toggleStage({
                            id: candId,
                            module: 'duplicates',
                            title: f.path.split('/').pop() ?? f.path,
                            path: f.path,
                            logicalBytes: grp.fileSize,
                            trueReclaimableBytes: grp.fileSize,
                            riskTier: 'review',
                            rebuildNote: `Duplicate copy matching ${grp.files[0].path}; moves to Trash.`,
                            actionType: 'trash',
                            lastUsedUnix: f.mtimeUnix,
                            staleDays: 0,
                          })}
                        class="inline-flex items-center gap-1 px-2.5 py-1 rounded-md text-[11.5px] font-medium border transition-colors
                          {staged
                            ? 'bg-[#34d399]/15 text-[#34d399] border-[#34d399]/35'
                            : 'bg-[#1b1f27] text-[#f1f5f9] border-white/[0.1] hover:bg-[#222732]'}"
                      >
                        {#if staged}
                          <Check size={11} aria-hidden="true" />
                          <span>Staged</span>
                        {:else}
                          <span>Trash Copy</span>
                        {/if}
                      </button>
                    {/if}
                  </div>
                </div>
              {/each}
            </div>
          </div>
        {/each}
      </div>
    {/if}
  {:else}
    {#if dfStore.loadingApps}
      <div class="panel p-4 space-y-3" aria-busy="true">
        {#each [1, 2, 3] as _}
          <div class="skeleton h-16 w-full"></div>
        {/each}
      </div>
    {:else if dfStore.appLeftovers.length === 0}
      <div class="panel p-8 text-center text-[#7c8798] text-[12.5px]">
        No orphaned bundle containers (&gt;2 MB) detected outside installed applications.
      </div>
    {:else}
      <div class="space-y-3">
        {#each dfStore.appLeftovers as grp (grp.id)}
          <div class="panel overflow-hidden">
            <div class="px-4 py-2.5 bg-[#111318] border-b border-white/[0.065] flex items-center justify-between">
              <div>
                <div class="text-[13px] font-semibold text-[#f1f5f9]">
                  {grp.appName} <span class="mono text-[11px] font-normal text-[#7c8798]">({grp.bundleId})</span>
                </div>
                <div class="text-[11.5px] text-[#a1aab8]">{grp.matchReason}</div>
              </div>
              <span class="mono text-[13px] font-semibold text-[#fbbf24]">
                {formatBytes(grp.totalBytes, unit)}
              </span>
            </div>

            <div class="divide-y divide-white/[0.045]">
              {#each grp.items as item (item.id)}
                {@const staged = Boolean(dfStore.stagedMap[item.id])}
                <div class="px-4 py-2.5 flex items-center justify-between gap-3 text-[12px] hover:bg-white/[0.02]">
                  <div class="min-w-0 flex-1">
                    <div class="text-[#f1f5f9] font-medium">{item.title}</div>
                    <div class="mono text-[11px] text-[#7c8798] truncate">{item.path}</div>
                  </div>
                  <div class="flex items-center gap-2 shrink-0">
                    <span class="mono text-[#f1f5f9] font-medium">{formatBytes(item.trueReclaimableBytes, unit)}</span>
                    <button
                      type="button"
                      onclick={() => dfStore.toggleStage(item)}
                      class="flex items-center gap-1 px-2.5 py-1 rounded-md text-[11.5px] font-medium border transition-colors
                        {staged
                          ? 'bg-[#34d399]/15 text-[#34d399] border-[#34d399]/35'
                          : 'bg-[#1b1f27] text-[#f1f5f9] border-white/[0.1] hover:bg-[#222732]'}"
                    >
                      {#if staged}
                        <Check size={12} aria-hidden="true" />
                        <span>Staged</span>
                      {:else}
                        <Plus size={12} aria-hidden="true" />
                        <span>Stage</span>
                      {/if}
                    </button>
                  </div>
                </div>
              {/each}
            </div>
          </div>
        {/each}
      </div>
    {/if}
  {/if}
</div>
