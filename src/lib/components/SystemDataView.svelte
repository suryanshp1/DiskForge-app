<script lang="ts">
  import { Camera, Check, ChevronDown, ChevronRight, Copy, FolderOpen, HardDrive, Plus, RefreshCw, ShieldAlert } from '@lucide/svelte';
  import { dfStore } from '../state.svelte';
  import { api } from '../api';
  import { formatBytes, tierMeta } from '../format';

  let expandedCat = $state<Record<string, boolean>>({ 'app-support': true });
  let copiedSnap = $state<string | null>(null);
  let unit = $derived(dfStore.unitMode);

  function toggleCat(id: string) {
    expandedCat = { ...expandedCat, [id]: !expandedCat[id] };
  }

  async function copyCommand(name: string, cmd: string) {
    try {
      await navigator.clipboard.writeText(cmd);
      copiedSnap = name;
      setTimeout(() => {
        if (copiedSnap === name) copiedSnap = null;
      }, 1600);
    } catch {
      // Clipboard may be restricted
    }
  }
</script>

<div class="p-5 space-y-5 overflow-y-auto flex-1">
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div>
      <h2 class="text-[17px] font-semibold tracking-tight text-[#f1f5f9] m-0">System Data & APFS Snapshots</h2>
      <p class="text-[12.5px] text-[#a1aab8] m-0 mt-0.5">
        Breaks down macOS "System Data" into inspectable Library caches, iOS backups, and local Time Machine snapshots.
      </p>
    </div>
    <button
      type="button"
      onclick={() => dfStore.loadSystemData()}
      disabled={dfStore.loadingSystem}
      class="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-[12px] font-medium transition-colors
        bg-[#1b1f27] text-[#f1f5f9] border border-white/[0.1] hover:bg-[#222732]"
    >
      <RefreshCw size={13} aria-hidden="true" class={dfStore.loadingSystem ? 'animate-spin text-[#34d399]' : 'text-[#a1aab8]'} />
      <span>{dfStore.loadingSystem ? 'Inspecting…' : 'Refresh System Data'}</span>
    </button>
  </div>

  {#if !dfStore.fdaStatus?.granted}
    <div class="panel p-3.5 flex items-center justify-between gap-3 border-l-2 border-l-[#fbbf24] bg-[#fbbf24]/8">
      <div class="flex items-center gap-2.5 text-[12.5px] text-[#fde68a]">
        <ShieldAlert size={16} aria-hidden="true" class="text-[#fbbf24] shrink-0" />
        <span>{dfStore.fdaStatus?.note}</span>
      </div>
      <button
        type="button"
        onclick={() => api.openFdaSettings()}
        class="mono text-[11px] font-medium px-2.5 py-1 rounded-md bg-[#fbbf24]/20 text-[#fde68a] border border-[#fbbf24]/35 hover:bg-[#fbbf24]/30 shrink-0 transition-colors"
      >
        Open System Settings →
      </button>
    </div>
  {/if}

  <!-- APFS Local Snapshots -->
  <section class="panel overflow-hidden">
    <div class="px-4 py-3 border-b border-white/[0.065] bg-[#111318] flex items-center justify-between">
      <div class="flex items-center gap-2">
        <Camera size={15} aria-hidden="true" class="text-[#60a5fa]" />
        <h3 class="text-[13px] font-semibold text-[#f1f5f9] m-0">Local APFS Snapshots ({dfStore.snapshots?.length ?? 0})</h3>
      </div>
      <span class="mono text-[11px] text-[#7c8798]">tmutil listlocalsnapshots /</span>
    </div>

    {#if (dfStore.snapshots?.length ?? 0) === 0}
      <div class="p-4 text-[12.5px] text-[#a1aab8]">
        No local Time Machine or third-party APFS snapshots detected on <code>/</code>.
      </div>
    {:else}
      <div class="divide-y divide-white/[0.05]">
        {#each dfStore.snapshots as snap (snap.name)}
          <div class="px-4 py-3 flex flex-wrap items-center justify-between gap-3 text-[12px]">
            <div>
              <div class="mono font-medium text-[#f1f5f9]">{snap.name}</div>
              <div class="text-[11.5px] text-[#a1aab8] mt-0.5">
                Provider: <span class="text-[#60a5fa]">{snap.provider}</span> · {snap.timestamp || 'Snapshot'}
              </div>
            </div>
            <button
              type="button"
              onclick={() => copyCommand(snap.name, snap.thinCommand)}
              title="Copy snapshot thin command"
              class="mono text-[11px] text-[#a1aab8] hover:text-[#f1f5f9] bg-[#090b0e] px-2.5 py-1 rounded-md border border-white/[0.08] inline-flex items-center gap-2 transition-colors"
            >
              <span>{snap.thinCommand}</span>
              {#if copiedSnap === snap.name}
                <Check size={12} class="text-[#34d399]" aria-hidden="true" />
              {:else}
                <Copy size={12} class="text-[#7c8798]" aria-hidden="true" />
              {/if}
            </button>
          </div>
        {/each}
      </div>
    {/if}
  </section>

  <!-- System Data Categories -->
  {#if dfStore.loadingSystem && dfStore.systemCategories.length === 0}
    <div class="space-y-3" aria-busy="true" aria-label="Loading system categories">
      {#each [1, 2, 3] as _}
        <div class="panel p-4 space-y-2.5">
          <div class="skeleton h-4 w-56"></div>
          <div class="skeleton h-3 w-80"></div>
        </div>
      {/each}
    </div>
  {:else}
    <div class="space-y-3">
      {#each dfStore.systemCategories as cat (cat.id)}
        {@const tm = tierMeta(cat.riskTier)}
        {@const open = Boolean(expandedCat[cat.id])}
        <div class="panel overflow-hidden">
          <button
            type="button"
            onclick={() => toggleCat(cat.id)}
            aria-expanded={open}
            class="w-full px-4 py-3 bg-[#111318] flex items-center justify-between gap-3 text-left hover:bg-[#171a21] transition-colors"
          >
            <div class="flex items-center gap-2.5 min-w-0">
              {#if open}
                <ChevronDown size={15} aria-hidden="true" class="text-[#a1aab8] shrink-0" />
              {:else}
                <ChevronRight size={15} aria-hidden="true" class="text-[#a1aab8] shrink-0" />
              {/if}
              <HardDrive size={15} aria-hidden="true" class="text-[#60a5fa] shrink-0" />
              <div class="min-w-0">
                <div class="text-[13.5px] font-semibold text-[#f1f5f9]">{cat.title}</div>
                <div class="text-[11.5px] text-[#a1aab8] truncate">{cat.description}</div>
              </div>
            </div>

            <div class="flex items-center gap-3 shrink-0">
              <span
                class="mono text-[10.5px] font-medium px-2 py-0.5 rounded border"
                style="color: {tm.color}; background: {tm.bg}; border-color: {tm.border};"
              >
                {tm.label}
              </span>
              <span class="mono text-[13px] font-semibold text-[#f1f5f9] w-[88px] text-right">
                {formatBytes(cat.physicalBytes, unit)}
              </span>
            </div>
          </button>

          {#if open && (cat.items?.length ?? 0) > 0}
            <div class="divide-y divide-white/[0.045] border-t border-white/[0.065]">
              {#each cat.items as item (item.id)}
                {@const itm = tierMeta(item.riskTier)}
                {@const staged = Boolean(dfStore.stagedMap[item.id])}
                <div class="px-4 py-3 flex items-center justify-between gap-3 text-[12.5px] hover:bg-white/[0.025] transition-colors">
                  <div class="min-w-0 flex-1">
                    <div class="flex items-center gap-2">
                      <span class="font-medium text-[#f1f5f9]">{item.title}</span>
                      <span
                        class="mono text-[10px] font-medium px-1.5 py-0.5 rounded"
                        style="color: {itm.color}; background: {itm.bg};"
                      >
                        {itm.label}
                      </span>
                    </div>
                    <div class="mono text-[11px] text-[#7c8798] truncate mt-0.5">{item.path}</div>
                    <div class="text-[11.5px] text-[#a1aab8] mt-0.5">{item.rebuildNote}</div>
                  </div>

                  <div class="flex items-center gap-2 shrink-0">
                    <span class="mono text-[12.5px] font-semibold text-[#f1f5f9] mr-1">
                      {formatBytes(item.trueReclaimableBytes, unit)}
                    </span>
                    <button
                      type="button"
                      onclick={() => api.revealInFinder(item.path)}
                      aria-label={`Reveal ${item.title} in Finder`}
                      title="Reveal in Finder"
                      class="p-1.5 rounded-md bg-white/[0.04] border border-white/[0.08] text-[#a1aab8] hover:text-[#f1f5f9] hover:bg-white/[0.08] transition-colors"
                    >
                      <FolderOpen size={13} aria-hidden="true" />
                    </button>
                    <button
                      type="button"
                      onclick={() => dfStore.toggleStage(item)}
                      disabled={item.riskTier === 'protected'}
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
          {/if}
        </div>
      {/each}
    </div>
  {/if}
</div>
