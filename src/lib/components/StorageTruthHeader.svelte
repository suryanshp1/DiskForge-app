<script lang="ts">
  import { AlertTriangle, CloudOff, HardDrive, RefreshCw, Search, ShieldCheck } from '@lucide/svelte';
  import { dfStore } from '../state.svelte';
  import { formatBytes } from '../format';

  let vol = $derived(dfStore.volume);
  let unit = $derived(dfStore.unitMode);

  let usedActivePct = $derived.by(() => {
    if (!vol || vol.totalBytes === 0) return 0;
    const active = Math.max(0, vol.usedBytes - dfStore.safeQuickCleanBytes);
    return Math.min(100, (active / vol.totalBytes) * 100);
  });

  let safePct = $derived.by(() => {
    if (!vol || vol.totalBytes === 0) return 0;
    return Math.min(25, (dfStore.safeQuickCleanBytes / vol.totalBytes) * 100);
  });

  let purgeablePct = $derived.by(() => {
    if (!vol || vol.totalBytes === 0) return 0;
    return Math.min(100, (vol.purgeableBytes / vol.totalBytes) * 100);
  });
</script>

<header class="border-b border-white/[0.075] bg-[#111318] shrink-0">
  <!-- Unified 52px Toolbar aligned seamlessly with SidebarRail -->
  <div class="h-[52px] px-5 flex items-center justify-between gap-3 border-b border-white/[0.055] titlebar-drag">
    <div class="flex items-center gap-3 min-w-0 titlebar-no-drag">
      <div class="flex items-center gap-2 min-w-0">
        <HardDrive size={15} aria-hidden="true" class="text-[#a1aab8] shrink-0" />
        <h1 class="text-[14px] font-semibold tracking-[-0.01em] text-[#f1f5f9] truncate m-0">
          {vol?.volumeName ?? 'Macintosh HD'}
        </h1>
        <span class="mono text-[11px] px-1.5 py-0.5 rounded bg-white/[0.05] text-[#a1aab8] border border-white/[0.07]">
          {vol?.filesystem ?? 'APFS'}
        </span>
      </div>

      <div aria-live="polite" class="hidden sm:flex items-center">
        {#if dfStore.scanning && dfStore.scanProgress}
          <div class="mono text-[11.5px] text-[#60a5fa] flex items-center gap-2 px-2.5 py-0.5 rounded-full bg-[#60a5fa]/10 border border-[#60a5fa]/25">
            <span class="w-1.5 h-1.5 rounded-full bg-[#60a5fa] animate-pulse" aria-hidden="true"></span>
            <span>
              {dfStore.scanProgress.scannedFiles.toLocaleString()} files ·
              {formatBytes(dfStore.scanProgress.physicalBytes, unit)} ·
              {dfStore.scanProgress.elapsedMs}ms
            </span>
          </div>
        {:else if dfStore.scanProgress?.done}
          <div class="mono text-[11.5px] text-[#7c8798] flex items-center gap-2">
            <span>{dfStore.scanProgress.scannedFiles.toLocaleString()} files</span>
            <span aria-hidden="true">·</span>
            <span
              class="inline-flex items-center gap-1 text-[#a1aab8]"
              title="Evicted iCloud/FileProvider placeholders skipped without triggering downloads"
            >
              <CloudOff size={12} aria-hidden="true" class="text-[#60a5fa]" />
              {dfStore.scanProgress.skippedDataless} cloud guarded
            </span>
            <span aria-hidden="true">·</span>
            <span>{dfStore.scanProgress.elapsedMs}ms</span>
          </div>
        {/if}
      </div>
    </div>

    <div class="flex items-center gap-2 titlebar-no-drag shrink-0">
      <button
        type="button"
        onclick={() => (dfStore.commandPaletteOpen = true)}
        title="Quick Search & Filter Palette (⌘K)"
        class="flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg text-[12px] font-medium transition-colors
          bg-[#090b0e] border border-white/[0.08] text-[#a1aab8] hover:text-[#f1f5f9] hover:border-white/[0.16]"
      >
        <Search size={13} aria-hidden="true" class="text-[#34d399]" />
        <span class="hidden md:inline">Search</span>
        <kbd class="mono text-[10px] px-1 py-0.5 rounded bg-white/[0.05] text-[#7c8798]">⌘K</kbd>
      </button>
      {#if dfStore.safeQuickCleanBytes > 0}
        <button
          type="button"
          onclick={() => dfStore.openPreviewManifest(dfStore.safeQuickCleanCandidates)}
          class="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-[12px] font-semibold transition-colors
            bg-[#34d399] text-[#090b0e] hover:bg-[#4adeaa]"
        >
          <ShieldCheck size={14} aria-hidden="true" />
          <span>Clean Safe Caches ({formatBytes(dfStore.safeQuickCleanBytes, unit)})</span>
        </button>
      {/if}
      <button
        type="button"
        onclick={() => dfStore.refreshVolume()}
        aria-label="Refresh APFS volume metrics"
        title="Refresh APFS volume metrics"
        class="p-1.5 rounded-lg bg-white/[0.04] border border-white/[0.08] text-[#a1aab8] hover:text-[#f1f5f9] hover:bg-white/[0.08] transition-colors"
      >
        <RefreshCw size={14} aria-hidden="true" />
      </button>
    </div>
  </div>

  <!-- Capacity Bar & Unified Telemetry Strip -->
  <div class="px-5 py-3">
    <!-- Calibrated Storage Allocation Track -->
    <div class="relative" aria-label="Disk capacity allocation">
      <div class="h-2.5 w-full rounded-full bg-[#090b0e] border border-white/[0.08] overflow-hidden flex">
        <div
          style="width: {usedActivePct.toFixed(2)}%"
          class="h-full bg-[#363e4d] border-r border-[#0d0f12] transition-all duration-300"
          title="Active Data"
        ></div>
        {#if safePct > 0}
          <div
            style="width: {safePct.toFixed(2)}%"
            class="h-full bg-[#34d399] border-r border-[#0d0f12] transition-all duration-300"
            title="Safe Reclaimable Caches"
          ></div>
        {/if}
        {#if purgeablePct > 0}
          <div
            style="width: {purgeablePct.toFixed(2)}%"
            class="h-full bg-[#60a5fa] border-r border-[#0d0f12] transition-all duration-300"
            title="macOS Purgeable Space"
          ></div>
        {/if}
      </div>
      <!-- Subtle 15% SSD wear headroom threshold tick at 85% mark -->
      <div
        class="absolute top-0 bottom-0 left-[85%] w-px bg-white/25 pointer-events-none"
        title="Recommended 15% physical free headroom for APFS & NVMe wear-leveling"
      ></div>
    </div>

    <!-- Clean Typographic Metric Strip (replaces 4 identical box-in-box cards) -->
    <div class="grid grid-cols-2 lg:grid-cols-4 divide-x divide-white/[0.07] mt-3">
      <div class="pr-4">
        <div class="flex items-center justify-between text-[11px] font-medium text-[#a1aab8]">
          <span class="inline-flex items-center gap-1.5">
            <span class="w-2 h-2 rounded-full bg-[#090b0e] border border-white/40" aria-hidden="true"></span>
            Physically Free
          </span>
          <span class="mono text-[#34d399] font-medium">{vol ? vol.freePercent.toFixed(1) : '0.0'}%</span>
        </div>
        <div class="mono text-[19px] font-semibold tracking-tight text-[#f1f5f9] mt-0.5">
          {vol ? formatBytes(vol.physicallyFreeBytes, unit) : '—'}
        </div>
      </div>

      <div class="px-4">
        <div class="flex items-center justify-between text-[11px] font-medium text-[#a1aab8]">
          <span class="inline-flex items-center gap-1.5">
            <span class="w-2 h-2 rounded-full bg-[#60a5fa]" aria-hidden="true"></span>
            Purgeable (Lazy)
          </span>
          <span class="mono text-[#7c8798]">APFS</span>
        </div>
        <div class="mono text-[17px] font-semibold text-[#60a5fa] mt-0.5">
          {vol ? formatBytes(vol.purgeableBytes, unit) : '—'}
        </div>
      </div>

      <div class="px-4">
        <div class="flex items-center justify-between text-[11px] font-medium text-[#a1aab8]">
          <span>Finder "Available"</span>
          <span class="mono text-[#7c8798]">of {vol ? formatBytes(vol.totalBytes, unit) : '—'}</span>
        </div>
        <div class="mono text-[17px] font-medium text-[#a1aab8] mt-0.5">
          {vol ? formatBytes(vol.availableBytes, unit) : '—'}
        </div>
      </div>

      <div class="pl-4">
        <div class="flex items-center justify-between text-[11px] font-medium text-[#a1aab8]">
          <span class="inline-flex items-center gap-1.5">
            <span class="w-2 h-2 rounded-full bg-[#34d399]" aria-hidden="true"></span>
            Staged Queue
          </span>
          <span class="mono text-[#7c8798]">{dfStore.stagedList.length} item{dfStore.stagedList.length === 1 ? '' : 's'}</span>
        </div>
        <div class="mono text-[17px] font-semibold mt-0.5 {dfStore.stagedBytes > 0 ? 'text-[#34d399]' : 'text-[#7c8798]'}">
          {formatBytes(dfStore.stagedBytes, unit)}
        </div>
      </div>
    </div>

    <!-- Conditional Honest Advisories -->
    {#if vol?.wearWarning || vol?.purgeableDivergenceAlert}
      <div class="mt-3 flex flex-wrap gap-2">
        {#if vol?.wearWarning}
          <div class="flex-1 min-w-[260px] flex items-center gap-2 px-3 py-2 rounded-lg bg-[#fbbf24]/8 border border-[#fbbf24]/25 border-l-2 border-l-[#fbbf24] text-[12px] text-[#fde68a]">
            <AlertTriangle size={14} aria-hidden="true" class="shrink-0 text-[#fbbf24]" />
            <span>
              <strong>SSD Wear Advisory:</strong> Physically Free is below 15%. Keep ≥15% unallocated for APFS copy-on-write and SSD wear-leveling.
            </span>
          </div>
        {/if}
        {#if vol?.purgeableDivergenceAlert}
          <div class="flex-1 min-w-[260px] flex items-center justify-between gap-2 px-3 py-2 rounded-lg bg-[#60a5fa]/8 border border-[#60a5fa]/25 border-l-2 border-l-[#60a5fa] text-[12px] text-[#dbeafe]">
            <span>
              <strong>Purgeable Divergence:</strong> Finder reports {formatBytes(vol.purgeableBytes, unit)} purgeable while physical blocks are tight. Inspect Snapshots (never run <code>sudo purge</code>).
            </span>
            <button
              type="button"
              onclick={() => { dfStore.activeTab = 'system'; dfStore.loadSystemData(); }}
              class="mono text-[11px] font-medium px-2.5 py-1 rounded bg-[#60a5fa]/20 hover:bg-[#60a5fa]/30 text-[#f1f5f9] shrink-0 transition-colors"
            >
              Inspect →
            </button>
          </div>
        {/if}
      </div>
    {/if}
  </div>
</header>
