<script lang="ts">
  import { Bot, Check, FolderOpen, Layers, Plus, RefreshCw, ShieldCheck } from '@lucide/svelte';
  import { dfStore } from '../state.svelte';
  import { api } from '../api';
  import { formatBytes, formatRelativeAge, tierMeta } from '../format';
  import type { AIModelEntry, CleanCandidate } from '../types';

  let unit = $derived(dfStore.unitMode);
  let providerFilter = $state<string>('all');

  let providers = $derived.by(() => {
    const set = new Set(dfStore.aiModels.map((m) => m.provider));
    return ['all', ...Array.from(set)];
  });

  let filteredModels = $derived.by(() => {
    if (providerFilter === 'all') return dfStore.aiModels;
    return dfStore.aiModels.filter((m) => m.provider === providerFilter);
  });

  let totalAIBytes = $derived(filteredModels.reduce((s, m) => s + m.physicalBytes, 0));

  function stageModel(m: AIModelEntry) {
    const cand: CleanCandidate = {
      id: m.id,
      module: m.provider,
      title: `${m.provider.toUpperCase()} · ${m.name}`,
      path: m.path,
      logicalBytes: m.physicalBytes,
      trueReclaimableBytes: m.physicalBytes,
      riskTier: m.riskTier,
      rebuildNote: m.rebuildNote,
      actionType: m.removeCommand ? 'cli' : 'trash',
      commands: m.removeCommand ? [m.removeCommand] : undefined,
      lastUsedUnix: m.lastUsedUnix,
      staleDays: 0,
    };
    dfStore.toggleStage(cand);
  }
</script>

<div class="p-5 space-y-5 overflow-y-auto flex-1">
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div>
      <h2 class="text-[17px] font-semibold tracking-tight text-[#f1f5f9] m-0">Local AI Models & Agent Hygiene</h2>
      <p class="text-[12.5px] text-[#a1aab8] m-0 mt-0.5">
        Inspects Ollama weights, Hugging Face hubs, LM Studio libraries, and regenerable IDE caches while hard-protecting transcripts & API keys.
      </p>
    </div>
    <div class="flex items-center gap-3">
      {#if totalAIBytes > 0}
        <span class="mono text-[12.5px] font-semibold text-[#f1f5f9]">
          {formatBytes(totalAIBytes, unit)} detected
        </span>
      {/if}
      <button
        type="button"
        onclick={() => dfStore.loadAIModels()}
        disabled={dfStore.loadingAI}
        class="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-[12px] font-medium transition-colors
          bg-[#1b1f27] text-[#f1f5f9] border border-white/[0.1] hover:bg-[#222732]"
      >
        <RefreshCw size={13} aria-hidden="true" class={dfStore.loadingAI ? 'animate-spin text-[#34d399]' : 'text-[#a1aab8]'} />
        <span>{dfStore.loadingAI ? 'Scanning AI Weights…' : 'Scan Local AI'}</span>
      </button>
    </div>
  </div>

  <!-- Hard Protection Guarantee Strip -->
  <div class="panel px-4 py-2.5 flex items-center gap-2.5 border-l-2 border-l-[#34d399] bg-[#34d399]/8 text-[12.5px] text-[#d1fae5]">
    <ShieldCheck size={16} aria-hidden="true" class="text-[#34d399] shrink-0" />
    <span>
      <strong>Hard-Protected Deny-List Active:</strong> <code>~/.claude</code>, <code>~/.codex</code>, Cursor user settings/chats, and <code>.env</code> credentials are never touchable.
    </span>
  </div>

  {#if providers.length > 2}
    <div class="flex flex-wrap gap-1.5" role="group" aria-label="Filter AI providers">
      {#each providers as p (p)}
        <button
          type="button"
          onclick={() => (providerFilter = p)}
          aria-pressed={providerFilter === p}
          class="px-2.5 py-1 rounded-md text-[11.5px] font-medium capitalize border transition-colors
            {providerFilter === p
              ? 'bg-[#1b1f27] text-[#34d399] border-[#34d399]/40'
              : 'bg-[#15181e] text-[#a1aab8] border-white/[0.07] hover:text-[#f1f5f9]'}"
        >
          {p === 'all' ? 'All Providers' : p}
        </button>
      {/each}
    </div>
  {/if}

  {#if dfStore.loadingAI && dfStore.aiModels.length === 0}
    <div class="panel p-4 space-y-3" aria-busy="true">
      {#each [1, 2, 3] as _}
        <div class="flex items-center justify-between gap-4">
          <div class="space-y-2 flex-1">
            <div class="skeleton h-4 w-52"></div>
            <div class="skeleton h-3 w-72"></div>
          </div>
          <div class="skeleton h-7 w-20"></div>
        </div>
      {/each}
    </div>
  {:else if filteredModels.length === 0}
    <div class="panel p-8 text-center text-[#7c8798] text-[12.5px]">
      No large local LLM weights or AI IDE caches detected on this Mac.
    </div>
  {:else}
    <div class="panel divide-y divide-white/[0.05]">
      {#each filteredModels as m (m.id)}
        {@const tm = tierMeta(m.riskTier)}
        {@const staged = Boolean(dfStore.stagedMap[m.id])}
        <div class="p-3.5 flex items-center justify-between gap-4 hover:bg-white/[0.025] transition-colors">
          <div class="min-w-0 flex-1 space-y-1">
            <div class="flex flex-wrap items-center gap-2">
              <Bot size={15} aria-hidden="true" class="text-[#60a5fa] shrink-0" />
              <span class="mono text-[10.5px] uppercase px-1.5 py-0.5 rounded bg-white/[0.06] text-[#a1aab8]">
                {m.provider}
              </span>
              <span class="text-[13px] font-semibold text-[#f1f5f9]">{m.name}</span>
              <span
                class="mono text-[10px] font-medium px-1.5 py-0.5 rounded border"
                style="color: {tm.color}; background: {tm.bg}; border-color: {tm.border};"
              >
                {tm.label}
              </span>
              {#if m.sharedBlobs}
                <span class="mono text-[10.5px] px-1.5 py-0.5 rounded bg-[#60a5fa]/12 text-[#60a5fa] inline-flex items-center gap-1">
                  <Layers size={10} aria-hidden="true" />
                  Shared Weight Blobs
                </span>
              {/if}
            </div>
            <div class="mono text-[11px] text-[#7c8798] truncate">{m.path}</div>
            <div class="text-[12px] text-[#a1aab8]">
              {m.rebuildNote} · Last used {formatRelativeAge(m.lastUsedUnix)}
            </div>
          </div>

          <div class="flex items-center gap-2.5 shrink-0">
            <span class="mono text-[13px] font-semibold text-[#f1f5f9]">
              {formatBytes(m.physicalBytes, unit)}
            </span>
            <button
              type="button"
              onclick={() => api.revealInFinder(m.path)}
              aria-label={`Reveal ${m.name} in Finder`}
              title="Reveal in Finder"
              class="p-1.5 rounded-md bg-white/[0.04] border border-white/[0.08] text-[#a1aab8] hover:text-[#f1f5f9] hover:bg-white/[0.08] transition-colors"
            >
              <FolderOpen size={13} aria-hidden="true" />
            </button>
            <button
              type="button"
              onclick={() => stageModel(m)}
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
                <span>{m.removeCommand ? 'Stage CLI' : 'Stage'}</span>
              {/if}
            </button>
          </div>
        </div>
      {/each}
    </div>
  {/if}
</div>
