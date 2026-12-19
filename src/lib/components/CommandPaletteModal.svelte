<script lang="ts">
  import { Check, Eye, FolderOpen, Globe, Plus, Search, Sparkles, X } from '@lucide/svelte';
  import { tick } from 'svelte';
  import { dfStore } from '../state.svelte';
  import { api } from '../api';
  import { formatBytes, tierMeta } from '../format';
  import type { CleanCandidate, NavTab, RiskTier, ScanNode } from '../types';

  interface SearchResult {
    id: string;
    title: string;
    path: string;
    bytes: number;
    riskTier: RiskTier;
    sourceLabel?: string;
    subtitle: string;
    tab: NavTab;
    subTab?: 'clutter' | 'duplicates' | 'apps';
    candidate?: CleanCandidate;
    scanNode?: ScanNode;
    staleDays?: number;
  }

  interface ParsedFilters {
    minBytes: number;
    tier: RiskTier | null;
    ext: string | null;
    from: string | null;
    minAgeDays: number;
    terms: string[];
    chips: string[];
  }

  let inputEl: HTMLInputElement | undefined = $state();
  let query = $state('');
  let activeIndex = $state(0);
  let unit = $derived(dfStore.unitMode);

  $effect(() => {
    if (dfStore.commandPaletteOpen) {
      query = '';
      activeIndex = 0;
      if (dfStore.clutterCandidates.length === 0) dfStore.loadClutterCandidates();
      if (dfStore.devCandidates.length === 0) dfStore.loadDevToolchains();
      if (dfStore.aiModels.length === 0) dfStore.loadAIModels();
      tick().then(() => inputEl?.focus());
    }
  });

  function parseQuery(raw: string): ParsedFilters {
    let minBytes = 0;
    let tier: RiskTier | null = null;
    let ext: string | null = null;
    let from: string | null = null;
    let minAgeDays = 0;
    const terms: string[] = [];
    const chips: string[] = [];

    const lower = raw.trim().toLowerCase();
    // Natural-language phrases inspired by Homy
    let cleaned = lower
      .replace(/\bbig\b/g, () => {
        minBytes = Math.max(minBytes, 100 * 1024 * 1024);
        chips.push('Size > 100 MB');
        return '';
      })
      .replace(/\bold\b/g, () => {
        minAgeDays = Math.max(minAgeDays, 30);
        chips.push('Older than 30d');
        return '';
      })
      .replace(/\binstallers?\b/g, () => {
        ext = '.dmg';
        return 'dmg pkg';
      });

    for (const tok of cleaned.split(/\s+/).filter(Boolean)) {
      const sizeMatch = tok.match(/^>(\d+(?:\.\d+)?)(mb|gb|kb)$/i);
      if (sizeMatch) {
        const val = parseFloat(sizeMatch[1]);
        const mult =
          sizeMatch[2] === 'gb'
            ? 1000 * 1000 * 1000
            : sizeMatch[2] === 'mb'
              ? 1000 * 1000
              : 1000;
        minBytes = Math.max(minBytes, Math.floor(val * mult));
        chips.push(`> ${sizeMatch[1]} ${sizeMatch[2].toUpperCase()}`);
        continue;
      }
      if (tok.startsWith('tier:')) {
        const t = tok.slice(5) as RiskTier;
        if (t === 'safe' || t === 'review' || t === 'danger' || t === 'protected') {
          tier = t;
          chips.push(`Tier: ${t}`);
          continue;
        }
      }
      if (tok.startsWith('ext:')) {
        ext = '.' + tok.slice(4).replace(/^\./, '');
        chips.push(`Ext: ${ext}`);
        continue;
      }
      if (tok.startsWith('from:')) {
        from = tok.slice(5);
        chips.push(`From: ${from}`);
        continue;
      }
      const ageMatch = tok.match(/^older:(\d+)d$/);
      if (ageMatch) {
        minAgeDays = Math.max(minAgeDays, parseInt(ageMatch[1], 10));
        chips.push(`Older > ${ageMatch[1]}d`);
        continue;
      }
      terms.push(tok);
    }

    return { minBytes, tier, ext, from, minAgeDays, terms, chips: [...new Set(chips)] };
  }

  let parsed = $derived(parseQuery(query));

  function flattenScanNodes(root: ScanNode | null, out: ScanNode[] = []): ScanNode[] {
    if (!root) return out;
    if (root.children) {
      for (const ch of root.children) {
        if (!ch.isAggregate) out.push(ch);
        if (ch.children && ch.children.length > 0) {
          flattenScanNodes(ch, out);
        }
      }
    }
    return out;
  }

  let allItems = $derived.by(() => {
    const results: SearchResult[] = [];
    const seenPaths = new Set<string>();

    for (const c of dfStore.clutterCandidates) {
      seenPaths.add(c.path);
      results.push({
        id: c.id,
        title: c.title,
        path: c.path,
        bytes: c.trueReclaimableBytes,
        riskTier: c.riskTier,
        sourceLabel: c.metadata?.sourceLabel,
        subtitle: c.rebuildNote,
        tab: 'duplicates',
        subTab: 'clutter',
        candidate: c,
        staleDays: c.staleDays,
      });
    }

    for (const d of dfStore.devCandidates) {
      if (seenPaths.has(d.path)) continue;
      seenPaths.add(d.path);
      results.push({
        id: d.id,
        title: d.title,
        path: d.path,
        bytes: d.trueReclaimableBytes,
        riskTier: d.riskTier,
        subtitle: d.rebuildNote,
        tab: 'devtools',
        candidate: d,
        staleDays: d.staleDays,
      });
    }

    for (const m of dfStore.aiModels) {
      if (seenPaths.has(m.path)) continue;
      seenPaths.add(m.path);
      results.push({
        id: m.id,
        title: m.name,
        path: m.path,
        bytes: m.physicalBytes,
        riskTier: m.riskTier,
        subtitle: `${m.provider} · ${m.rebuildNote}`,
        tab: 'ai',
      });
    }

    for (const n of flattenScanNodes(dfStore.scanTree)) {
      if (seenPaths.has(n.path)) continue;
      seenPaths.add(n.path);
      const ageDays = n.mtimeUnix ? Math.floor((Date.now() / 1000 - n.mtimeUnix) / 86400) : 0;
      results.push({
        id: `node-${n.id}`,
        title: n.name,
        path: n.path,
        bytes: n.physicalBytes,
        riskTier: n.riskTier,
        subtitle: `${n.category} · ${n.rebuildNote}`,
        tab: 'spatial',
        scanNode: n,
        staleDays: ageDays,
      });
    }

    return results;
  });

  let matches = $derived.by(() => {
    const f = parsed;
    const filtered = allItems.filter((item) => {
      if (f.minBytes > 0 && item.bytes < f.minBytes) return false;
      if (f.tier && item.riskTier !== f.tier) return false;
      if (f.ext && !item.path.toLowerCase().endsWith(f.ext) && !item.title.toLowerCase().includes(f.ext.slice(1))) {
        return false;
      }
      if (f.from) {
        const src = (item.sourceLabel ?? '').toLowerCase();
        if (!src.includes(f.from)) return false;
      }
      if (f.minAgeDays > 0 && (item.staleDays ?? 0) < f.minAgeDays) return false;
      if (f.terms.length > 0) {
        const hay = `${item.title} ${item.path} ${item.subtitle} ${item.sourceLabel ?? ''}`.toLowerCase();
        for (const t of f.terms) {
          if (!hay.includes(t)) return false;
        }
      }
      return true;
    });

    filtered.sort((a, b) => b.bytes - a.bytes);
    return filtered.slice(0, 30);
  });

  function close() {
    dfStore.commandPaletteOpen = false;
  }

  function openItem(item: SearchResult) {
    dfStore.activeTab = item.tab;
    if (item.subTab) {
      dfStore.duplicatesSubTab = item.subTab;
    }
    if (item.scanNode) {
      dfStore.selectNode(item.scanNode);
    }
    close();
  }

  function handleKeydown(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      e.preventDefault();
      close();
      return;
    }
    if (e.key === 'ArrowDown' && matches.length > 0) {
      e.preventDefault();
      activeIndex = (activeIndex + 1) % matches.length;
      return;
    }
    if (e.key === 'ArrowUp' && matches.length > 0) {
      e.preventDefault();
      activeIndex = (activeIndex - 1 + matches.length) % matches.length;
      return;
    }
    const current = matches[activeIndex];
    if (!current) return;

    if (e.key === 'Enter' && e.metaKey) {
      e.preventDefault();
      api.revealInFinder(current.path);
      return;
    }
    if (e.key === 'Enter') {
      e.preventDefault();
      openItem(current);
      return;
    }
    if (e.key === ' ' && document.activeElement !== inputEl) {
      e.preventDefault();
      api.quickLookPreview(current.path).catch(() => {});
    }
  }
</script>

{#if dfStore.commandPaletteOpen}
  <div
    class="fixed inset-0 z-50 bg-black/65 backdrop-blur-sm flex items-start justify-center pt-[10vh] p-4"
    role="dialog"
    aria-modal="true"
    aria-label="DiskForge Quick Search & Filter Palette"
    tabindex="-1"
    onkeydown={handleKeydown}
    onclick={(e) => e.target === e.currentTarget && close()}
  >
    <div class="w-full max-w-[660px] rounded-xl bg-[#15181e] border border-white/[0.14] shadow-2xl overflow-hidden flex flex-col max-h-[75vh]">
      <!-- Search Bar -->
      <div class="px-4 py-3 border-b border-white/[0.08] bg-[#111318] flex items-center gap-3">
        <Search size={16} aria-hidden="true" class="text-[#34d399] shrink-0" />
        <input
          bind:this={inputEl}
          type="text"
          bind:value={query}
          oninput={() => (activeIndex = 0)}
          placeholder="Search files or type filters: >500mb, tier:safe, ext:dmg, from:github, older:30d, big old"
          class="flex-1 bg-transparent border-0 text-[13.5px] text-[#f1f5f9] placeholder-[#7c8798] focus:outline-none"
        />
        <button
          type="button"
          onclick={close}
          aria-label="Close search palette"
          class="p-1 rounded text-[#7c8798] hover:text-[#f1f5f9]"
        >
          <X size={15} aria-hidden="true" />
        </button>
      </div>

      <!-- Active Natural/Chip Filter Strip -->
      <div class="px-4 py-2 border-b border-white/[0.06] bg-[#0d0f12] flex flex-wrap items-center gap-1.5 text-[11px]">
        <span class="inline-flex items-center gap-1 text-[#7c8798] mr-1">
          <Sparkles size={11} aria-hidden="true" class="text-[#34d399]" />
          <span>Quick filters:</span>
        </span>
        {#if parsed.chips.length > 0}
          {#each parsed.chips as chip (chip)}
            <span class="mono px-2 py-0.5 rounded bg-[#34d399]/15 text-[#34d399] border border-[#34d399]/30">
              {chip}
            </span>
          {/each}
        {:else}
          {#each ['tier:safe', 'ext:dmg', '>500mb', 'from:github', 'big old'] as preset (preset)}
            <button
              type="button"
              onclick={() => {
                query = query ? `${query} ${preset}` : preset;
                activeIndex = 0;
              }}
              class="mono px-2 py-0.5 rounded bg-white/[0.04] text-[#a1aab8] border border-white/[0.08] hover:text-[#f1f5f9] hover:border-white/[0.16] transition-colors"
            >
              {preset}
            </button>
          {/each}
        {/if}
      </div>

      <!-- Results -->
      <div class="flex-1 overflow-y-auto divide-y divide-white/[0.045]" role="listbox" aria-label="Search results">
        {#if matches.length === 0}
          <div class="p-8 text-center text-[#7c8798] text-[12.5px]">
            No scanned files, installers, dev caches, or AI models match this query.
          </div>
        {:else}
          {#each matches as item, idx (item.id)}
            {@const tm = tierMeta(item.riskTier)}
            {@const staged = Boolean(dfStore.stagedMap[item.id])}
            <div
              class="px-4 py-2.5 flex items-center justify-between gap-3 cursor-pointer transition-colors
                {idx === activeIndex ? 'bg-[#1b1f27]' : 'hover:bg-white/[0.025]'}"
              onmouseenter={() => (activeIndex = idx)}
              onclick={() => openItem(item)}
              onkeydown={(e) => {
                if (e.key === 'Enter') openItem(item);
              }}
              role="option"
              aria-selected={idx === activeIndex}
              tabindex="-1"
            >
              <div class="min-w-0 flex-1">
                <div class="flex items-center gap-2">
                  <span class="text-[12.5px] font-medium text-[#f1f5f9] truncate">{item.title}</span>
                  <span
                    class="mono text-[10px] font-medium px-1.5 py-0.5 rounded border shrink-0"
                    style="color: {tm.color}; background: {tm.bg}; border-color: {tm.border};"
                  >
                    {tm.label}
                  </span>
                  {#if item.sourceLabel}
                    <span class="mono inline-flex items-center gap-1 text-[10px] px-1.5 py-0.5 rounded bg-[#60a5fa]/12 text-[#60a5fa] border border-[#60a5fa]/25 shrink-0">
                      <Globe size={9} aria-hidden="true" />
                      <span>{item.sourceLabel}</span>
                    </span>
                  {/if}
                </div>
                <div class="mono text-[10.5px] text-[#7c8798] truncate mt-0.5">{item.path}</div>
              </div>

              <div class="flex items-center gap-1.5 shrink-0">
                <span class="mono text-[12px] font-semibold text-[#f1f5f9] mr-1">
                  {formatBytes(item.bytes, unit)}
                </span>
                <button
                  type="button"
                  onclick={(e) => {
                    e.stopPropagation();
                    api.quickLookPreview(item.path).catch(() => {});
                  }}
                  title="Quick Look Preview"
                  aria-label={`Quick Look ${item.title}`}
                  class="p-1.5 rounded bg-white/[0.04] border border-white/[0.08] text-[#a1aab8] hover:text-[#f1f5f9]"
                >
                  <Eye size={12} aria-hidden="true" />
                </button>
                <button
                  type="button"
                  onclick={(e) => {
                    e.stopPropagation();
                    api.revealInFinder(item.path);
                  }}
                  title="Reveal in Finder (⌘Return)"
                  aria-label={`Reveal ${item.title} in Finder`}
                  class="p-1.5 rounded bg-white/[0.04] border border-white/[0.08] text-[#a1aab8] hover:text-[#f1f5f9]"
                >
                  <FolderOpen size={12} aria-hidden="true" />
                </button>
                {#if item.candidate || item.scanNode}
                  <button
                    type="button"
                    disabled={item.riskTier === 'protected'}
                    onclick={(e) => {
                      e.stopPropagation();
                      if (item.candidate) dfStore.toggleStage(item.candidate);
                      else if (item.scanNode) dfStore.stageNode(item.scanNode);
                    }}
                    class="inline-flex items-center gap-1 px-2 py-1 rounded text-[11px] font-medium border transition-colors
                      {staged
                        ? 'bg-[#34d399]/15 text-[#34d399] border-[#34d399]/35'
                        : 'bg-[#1b1f27] text-[#f1f5f9] border-white/[0.1] hover:bg-[#222732]'}"
                  >
                    {#if staged}
                      <Check size={11} aria-hidden="true" />
                      <span>Staged</span>
                    {:else}
                      <Plus size={11} aria-hidden="true" />
                      <span>Stage</span>
                    {/if}
                  </button>
                {/if}
              </div>
            </div>
          {/each}
        {/if}
      </div>

      <!-- Footer Hint Bar -->
      <div class="px-4 py-2 border-t border-white/[0.08] bg-[#111318] flex items-center justify-between text-[11px] text-[#7c8798] mono">
        <span>↑↓ Navigate · ↵ Open View · ⌘↵ Finder</span>
        <span>ESC Close</span>
      </div>
    </div>
  </div>
{/if}
