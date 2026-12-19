<script lang="ts">
  import { AlertOctagon, Box, Check, Container, FolderOpen, Link2, Plus, RefreshCw, Terminal } from '@lucide/svelte';
  import { dfStore } from '../state.svelte';
  import { api } from '../api';
  import { formatBytes, tierMeta } from '../format';
  import type { CleanCandidate, ContainerRuntimeStatus } from '../types';

  let moduleFilter = $state<string>('all');
  let staleOnly = $state(false);
  let unit = $derived(dfStore.unitMode);

  let installedRuntimes = $derived(dfStore.containers.filter((c) => c.installed));
  let missingRuntimes = $derived(dfStore.containers.filter((c) => !c.installed));

  const filters = [
    { id: 'all', label: 'All Toolchains' },
    { id: 'node', label: 'Node / JS Projects' },
    { id: 'js-cache', label: 'JS Caches (_npx, pnpm)' },
    { id: 'xcode', label: 'Xcode & Simulators' },
    { id: 'rust', label: 'Rust / Cargo' },
    { id: 'go', label: 'Go Cache' },
    { id: 'python', label: 'Python (uv/pip)' },
    { id: 'gradle', label: 'Gradle / Android' },
    { id: 'homebrew', label: 'Homebrew' },
  ];

  let filteredCandidates = $derived.by(() => {
    return dfStore.devCandidates.filter((c) => {
      if (moduleFilter !== 'all') {
        if (moduleFilter === 'gradle' && c.module !== 'gradle' && c.module !== 'android') return false;
        else if (moduleFilter !== 'gradle' && c.module !== moduleFilter) return false;
      }
      if (staleOnly && c.staleDays < 30) return false;
      return true;
    });
  });

  function stageContainerAction(rt: ContainerRuntimeStatus, mode: 'prune' | 'compact') {
    const cmds = mode === 'compact' ? (rt.compactCommands ?? []) : (rt.pruneSafeCommands ?? []);
    if (cmds.length === 0) return;
    const cand: CleanCandidate = {
      id: `ct-${rt.runtime}-${mode}`,
      module: rt.runtime,
      title: `${rt.displayName} · ${mode === 'compact' ? 'Prune & Compact VM' : 'Safe Engine Prune'}`,
      path: rt.diskImagePath || rt.socketPath,
      logicalBytes: rt.physicalHostBytes,
      trueReclaimableBytes: mode === 'compact' ? Math.max(rt.slackBytes, rt.buildCacheBytes) : rt.buildCacheBytes,
      riskTier: mode === 'compact' ? 'review' : 'safe',
      rebuildNote: rt.notes,
      actionType: 'cli',
      commands: cmds,
      lastUsedUnix: Math.floor(Date.now() / 1000),
      staleDays: 0,
    };
    dfStore.openPreviewManifest([cand]);
  }

  async function quitAndRefresh(proc: string) {
    await api.quitAppProcess(proc);
    setTimeout(() => dfStore.loadDevToolchains(), 1200);
  }
</script>

<div class="p-5 space-y-6 overflow-y-auto flex-1">
  <!-- Unified Multi-Runtime Container Command Center -->
  <section class="space-y-3">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h2 class="text-[17px] font-semibold tracking-tight text-[#f1f5f9] m-0">Container VM Command Center</h2>
        <p class="text-[12.5px] text-[#a1aab8] m-0 mt-0.5">
          Separates sparse virtual caps from real host SSD allocation and reclaimable VM slack.
        </p>
      </div>
      <button
        type="button"
        onclick={() => dfStore.loadContainers()}
        disabled={dfStore.loadingContainers}
        class="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-[12px] font-medium transition-colors
          bg-[#1b1f27] text-[#f1f5f9] border border-white/[0.1] hover:bg-[#222732]"
      >
        <RefreshCw size={13} aria-hidden="true" class={dfStore.loadingContainers ? 'animate-spin text-[#34d399]' : 'text-[#a1aab8]'} />
        <span>Probe Runtimes</span>
      </button>
    </div>

    {#if installedRuntimes.length === 0 && !dfStore.loadingContainers}
      <div class="panel p-5 text-[12.5px] text-[#a1aab8]">
        No container runtimes (Docker Desktop, OrbStack, Colima, Podman, or Lima) detected on this Mac.
      </div>
    {:else}
      <div class="grid grid-cols-1 xl:grid-cols-2 gap-3.5">
        {#each installedRuntimes as rt (rt.runtime)}
          {@const cap = Math.max(1, rt.apparentCapBytes, rt.physicalHostBytes)}
          {@const engPct = Math.min(100, (rt.internalEngineBytes / cap) * 100)}
          {@const slackPct = Math.min(100 - engPct, (rt.slackBytes / cap) * 100)}
          <div class="panel p-4 flex flex-col justify-between gap-3.5">
            <div class="flex items-start justify-between gap-2">
              <div class="flex items-center gap-2.5 min-w-0">
                <div class="w-8 h-8 rounded-lg bg-[#090b0e] border border-white/[0.08] flex items-center justify-center shrink-0">
                  <Container size={16} aria-hidden="true" class={rt.running ? 'text-[#34d399]' : 'text-[#7c8798]'} />
                </div>
                <div class="min-w-0">
                  <div class="flex items-center gap-2">
                    <span class="text-[13.5px] font-semibold text-[#f1f5f9]">{rt.displayName}</span>
                    {#if rt.running}
                      <span class="mono text-[10px] font-medium px-1.5 py-0.5 rounded bg-[#34d399]/15 text-[#34d399] border border-[#34d399]/30">
                        Running
                      </span>
                    {:else}
                      <span class="mono text-[10px] font-medium px-1.5 py-0.5 rounded bg-white/[0.06] text-[#a1aab8]">
                        Stopped
                      </span>
                    {/if}
                  </div>
                  {#if rt.diskImagePath}
                    <div class="mono text-[10.5px] text-[#7c8798] truncate max-w-[340px] mt-0.5">{rt.diskImagePath}</div>
                  {/if}
                </div>
              </div>
              {#if rt.slackBytes > 0}
                <span class="mono text-[11px] font-medium px-2 py-0.5 rounded bg-[#fbbf24]/12 text-[#fbbf24] border border-[#fbbf24]/30 shrink-0">
                  {formatBytes(rt.slackBytes, unit)} slack
                </span>
              {/if}
            </div>

            <!-- Visual Allocation Breakdown Bar -->
            <div class="space-y-1.5">
              <div class="h-2 rounded-full bg-[#090b0e] border border-white/[0.08] overflow-hidden flex">
                <div style="width: {engPct.toFixed(1)}%" class="bg-[#60a5fa]" title="Internal Engine"></div>
                <div style="width: {slackPct.toFixed(1)}%" class="bg-[#fbbf24]" title="Reclaimable VM Slack"></div>
              </div>
              <div class="grid grid-cols-3 gap-2 text-[11.5px] pt-1">
                <div>
                  <div class="text-[10.5px] text-[#7c8798]">Physical On-Disk</div>
                  <div class="mono text-[#f1f5f9] font-semibold">{formatBytes(rt.physicalHostBytes, unit)}</div>
                </div>
                <div>
                  <div class="text-[10.5px] text-[#7c8798]">Internal Engine</div>
                  <div class="mono text-[#60a5fa] font-medium">{formatBytes(rt.internalEngineBytes, unit)}</div>
                </div>
                <div>
                  <div class="text-[10.5px] text-[#7c8798]">Sparse Cap</div>
                  <div class="mono text-[#a1aab8]">{formatBytes(rt.apparentCapBytes, unit)}</div>
                </div>
              </div>
            </div>

            {#if rt.running}
              <div class="flex flex-wrap items-center gap-x-4 gap-y-1 mono text-[11px] text-[#a1aab8] pt-1 border-t border-white/[0.055]">
                <span>Images: <strong class="text-[#f1f5f9]">{rt.imagesCount}</strong></span>
                <span>Stopped: <strong class="text-[#f1f5f9]">{rt.stoppedContainers}</strong></span>
                <span>BuildCache: <strong class="text-[#34d399]">{formatBytes(rt.buildCacheBytes, unit)}</strong></span>
                <span>Volumes: <strong class="text-[#fbbf24]">{formatBytes(rt.volumesBytes, unit)}</strong></span>
              </div>
            {/if}

            <p class="text-[11.5px] text-[#a1aab8] m-0 leading-relaxed">{rt.notes}</p>

            <div class="flex items-center gap-2 pt-0.5">
              {#if (rt.pruneSafeCommands?.length ?? 0) > 0}
                <button
                  type="button"
                  onclick={() => stageContainerAction(rt, 'prune')}
                  disabled={!rt.running}
                  class="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-[12px] font-semibold transition-colors
                    bg-[#34d399]/15 text-[#34d399] border border-[#34d399]/35 hover:bg-[#34d399]/25"
                >
                  <Terminal size={12} aria-hidden="true" />
                  <span>Preview Safe Prune</span>
                </button>
              {/if}
              {#if rt.compactSupported && (rt.compactCommands?.length ?? 0) > 0}
                <button
                  type="button"
                  onclick={() => stageContainerAction(rt, 'compact')}
                  disabled={!rt.running && rt.runtime === 'docker-desktop'}
                  class="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-[12px] font-medium transition-colors
                    bg-[#1b1f27] text-[#f1f5f9] border border-white/[0.1] hover:bg-[#222732]"
                >
                  <span>Compact Sparse VM (fstrim)</span>
                </button>
              {/if}
            </div>
          </div>
        {/each}
      </div>
    {/if}

    {#if missingRuntimes.length > 0}
      <div class="text-[11.5px] text-[#7c8798] px-1">
        Not installed on this Mac: {missingRuntimes.map((r) => r.displayName).join(' · ')}
      </div>
    {/if}
  </section>

  <!-- Developer Toolchains & Polyglot Projects -->
  <section class="space-y-3">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h2 class="text-[17px] font-semibold tracking-tight text-[#f1f5f9] m-0">Developer Toolchains & Stale Workspaces</h2>
        <p class="text-[12.5px] text-[#a1aab8] m-0 mt-0.5">
          Hardlink-deduplicated Node/pnpm/Bun artifacts, Xcode DerivedData & Simulators, Go, Rust, Python, Gradle, and Homebrew.
        </p>
      </div>
      <div class="flex items-center gap-2">
        <label class="flex items-center gap-2 text-[12px] text-[#a1aab8] cursor-pointer px-2.5 py-1.5 rounded-lg bg-[#15181e] border border-white/[0.08] hover:border-white/[0.15] transition-colors">
          <input type="checkbox" bind:checked={staleOnly} class="accent-[#34d399]" />
          <span>Stale &gt; 30d only</span>
        </label>
        <button
          type="button"
          onclick={() => dfStore.loadDevToolchains()}
          disabled={dfStore.loadingDev}
          class="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-[12px] font-semibold transition-colors
            bg-[#34d399] text-[#090b0e] hover:bg-[#4adeaa]"
        >
          <RefreshCw size={13} aria-hidden="true" class={dfStore.loadingDev ? 'animate-spin' : ''} />
          <span>{dfStore.loadingDev ? 'Scanning Toolchains…' : 'Scan Dev Toolchains'}</span>
        </button>
      </div>
    </div>

    <!-- Filter Pills -->
    <div class="flex flex-wrap gap-1.5" role="group" aria-label="Filter developer toolchains">
      {#each filters as f (f.id)}
        <button
          type="button"
          onclick={() => (moduleFilter = f.id)}
          aria-pressed={moduleFilter === f.id}
          class="px-2.5 py-1 rounded-md text-[11.5px] font-medium border transition-colors
            {moduleFilter === f.id
              ? 'bg-[#1b1f27] text-[#34d399] border-[#34d399]/40'
              : 'bg-[#15181e] text-[#a1aab8] border-white/[0.07] hover:text-[#f1f5f9]'}"
        >
          {f.label}
        </button>
      {/each}
    </div>

    <!-- Results List -->
    {#if dfStore.loadingDev && dfStore.devCandidates.length === 0}
      <div class="panel p-4 space-y-3" aria-busy="true">
        {#each [1, 2, 3, 4] as _}
          <div class="flex items-center justify-between gap-4">
            <div class="space-y-2 flex-1">
              <div class="skeleton h-4 w-48"></div>
              <div class="skeleton h-3 w-80"></div>
            </div>
            <div class="skeleton h-7 w-24"></div>
          </div>
        {/each}
      </div>
    {:else if filteredCandidates.length === 0}
      <div class="panel p-6 text-center text-[#7c8798] text-[12.5px]">
        No matching toolchain artifacts found. Click "Scan Dev Toolchains" to probe caches and stale project workspaces.
      </div>
    {:else}
      <div class="panel divide-y divide-white/[0.05]">
        {#each filteredCandidates as cand (cand.id)}
          {@const tm = tierMeta(cand.riskTier)}
          {@const staged = Boolean(dfStore.stagedMap[cand.id])}
          <div class="p-3.5 flex items-center justify-between gap-4 hover:bg-white/[0.025] transition-colors">
            <div class="min-w-0 flex-1 space-y-1">
              <div class="flex flex-wrap items-center gap-2">
                <Box size={14} aria-hidden="true" class="text-[#60a5fa] shrink-0" />
                <span class="text-[13px] font-semibold text-[#f1f5f9]">{cand.title}</span>
                <span
                  class="mono text-[10px] font-medium px-1.5 py-0.5 rounded border"
                  style="color: {tm.color}; background: {tm.bg}; border-color: {tm.border};"
                >
                  {tm.label}
                </span>
                {#if cand.staleDays >= 30}
                  <span class="mono text-[10.5px] px-1.5 py-0.5 rounded bg-white/[0.06] text-[#a1aab8]">
                    {cand.staleDays}d idle
                  </span>
                {/if}
                {#if cand.metadata?.lockfile && cand.metadata.lockfile !== 'none'}
                  <span class="mono text-[10.5px] px-1.5 py-0.5 rounded bg-[#60a5fa]/12 text-[#60a5fa] inline-flex items-center gap-1">
                    <Link2 size={10} aria-hidden="true" />
                    {cand.metadata.lockfile}
                  </span>
                {/if}
                {#if cand.runningProcess}
                  <span class="mono text-[10.5px] px-1.5 py-0.5 rounded bg-[#f87171]/15 text-[#fecaca] border border-[#f87171]/35 inline-flex items-center gap-1">
                    <AlertOctagon size={10} aria-hidden="true" />
                    Active: {cand.runningProcess}
                  </span>
                {/if}
              </div>

              <div class="mono text-[11px] text-[#7c8798] truncate">{cand.path}</div>
              <div class="text-[12px] text-[#a1aab8]">{cand.rebuildNote}</div>
            </div>

            <div class="flex items-center gap-2.5 shrink-0">
              <div class="text-right">
                <div class="mono text-[13px] font-semibold text-[#34d399]">
                  {formatBytes(cand.trueReclaimableBytes, unit)}
                </div>
                {#if cand.logicalBytes > cand.trueReclaimableBytes * 1.15}
                  <div class="mono text-[10.5px] text-[#7c8798]">
                    {formatBytes(cand.logicalBytes, unit)} logical
                  </div>
                {/if}
              </div>

              {#if cand.runningProcess}
                <button
                  type="button"
                  onclick={() => quitAndRefresh(cand.runningProcess!)}
                  class="px-2.5 py-1.5 rounded-md text-[11.5px] font-medium bg-[#f87171]/15 text-[#fecaca] border border-[#f87171]/35 hover:bg-[#f87171]/25 transition-colors"
                >
                  Quit {cand.runningProcess}
                </button>
              {/if}

              <button
                type="button"
                onclick={() => api.revealInFinder(cand.path)}
                aria-label={`Reveal ${cand.title} in Finder`}
                title="Reveal in Finder"
                class="p-1.5 rounded-md bg-white/[0.04] border border-white/[0.08] text-[#a1aab8] hover:text-[#f1f5f9] hover:bg-white/[0.08] transition-colors"
              >
                <FolderOpen size={13} aria-hidden="true" />
              </button>

              <button
                type="button"
                onclick={() => dfStore.toggleStage(cand)}
                disabled={cand.riskTier === 'protected'}
                class="flex items-center gap-1 px-2.5 py-1.5 rounded-md text-[11.5px] font-medium border transition-colors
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
  </section>
</div>
