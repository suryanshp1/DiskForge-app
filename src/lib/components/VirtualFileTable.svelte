<script lang="ts">
  import { Check, Cloud, File, Folder, Link2, Plus, Search, X } from '@lucide/svelte';
  import { onMount } from 'svelte';
  import { dfStore } from '../state.svelte';
  import { api } from '../api';
  import { formatBytes, formatRelativeAge, tierMeta } from '../format';
  import type { ScanNode } from '../types';

  const ROW_H = 40;
  let scrollEl: HTMLDivElement | undefined = $state();
  let filterInputEl: HTMLInputElement | undefined = $state();
  let viewportH = $state(240);
  let scrollTop = $state(0);
  let sortBy = $state<'physical' | 'reclaimable' | 'age'>('physical');
  let filterQuery = $state('');

  let rows = $derived.by(() => {
    const q = filterQuery.trim().toLowerCase();
    const list = [...(dfStore.scanTree?.children ?? [])].filter((item) => {
      if (!q) return true;
      return item.name.toLowerCase().includes(q) || item.category.toLowerCase().includes(q);
    });
    list.sort((a, b) => {
      if (sortBy === 'reclaimable') return b.trueReclaimableBytes - a.trueReclaimableBytes;
      if (sortBy === 'age') return a.mtimeUnix - b.mtimeUnix;
      return b.physicalBytes - a.physicalBytes;
    });
    return list;
  });

  let startIdx = $derived(Math.max(0, Math.floor(scrollTop / ROW_H) - 2));
  let visibleCount = $derived(Math.ceil(viewportH / ROW_H) + 5);
  let visibleRows = $derived(rows.slice(startIdx, startIdx + visibleCount));
  let totalHeight = $derived(rows.length * ROW_H);

  function handleRowClick(node: ScanNode) {
    dfStore.selectNode(node);
  }

  function handleRowKeydown(e: KeyboardEvent, row: ScanNode, rowIdx: number) {
    if (e.key === 'Enter' && e.metaKey) {
      e.preventDefault();
      if (!row.isAggregate) api.revealInFinder(row.path);
      return;
    }
    if (e.key === 'Enter') {
      e.preventDefault();
      if (row.isDir) {
        dfStore.drillInto(row);
      } else {
        handleRowClick(row);
      }
      return;
    }
    if (e.key === ' ') {
      e.preventDefault();
      if (!row.isAggregate && !row.isDataless) {
        api.quickLookPreview(row.path).catch(() => {});
      }
      return;
    }
    if (e.key === 'Backspace' && e.metaKey) {
      e.preventDefault();
      dfStore.stageNode(row);
      return;
    }
    if (e.key === 'ArrowDown' && rowIdx + 1 < rows.length) {
      e.preventDefault();
      dfStore.selectNode(rows[rowIdx + 1]);
      return;
    }
    if (e.key === 'ArrowUp' && rowIdx > 0) {
      e.preventDefault();
      dfStore.selectNode(rows[rowIdx - 1]);
    }
  }

  onMount(() => {
    const obs = new ResizeObserver((entries) => {
      for (const ent of entries) {
        viewportH = Math.max(120, ent.contentRect.height);
      }
    });
    if (scrollEl) obs.observe(scrollEl);

    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'f') {
        e.preventDefault();
        filterInputEl?.focus();
      }
    };
    window.addEventListener('keydown', onKey);
    return () => {
      obs.disconnect();
      window.removeEventListener('keydown', onKey);
    };
  });
</script>

<section class="panel flex-1 min-h-[190px] flex flex-col overflow-hidden" aria-label="Directory contents">
  <!-- Header, Filter & Sort Bar -->
  <div class="px-3.5 py-2 border-b border-white/[0.065] bg-[#111318] flex flex-wrap items-center justify-between gap-2 shrink-0">
    <div class="flex items-center gap-2.5 min-w-0">
      <span class="text-[12px] font-semibold text-[#f1f5f9]">
        Directory Contents <span class="mono font-normal text-[#7c8798] ml-1">({rows.length})</span>
      </span>
      <div class="relative flex items-center">
        <Search size={12} aria-hidden="true" class="absolute left-2 text-[#7c8798] pointer-events-none" />
        <input
          bind:this={filterInputEl}
          type="text"
          bind:value={filterQuery}
          placeholder="Filter folder… (⌘F)"
          aria-label="Filter current directory"
          class="w-[155px] pl-6 pr-6 py-1 rounded-md bg-[#090b0e] border border-white/[0.08] text-[11.5px] text-[#f1f5f9] placeholder-[#7c8798] focus:border-[#34d399]/50 focus:outline-none"
        />
        {#if filterQuery}
          <button
            type="button"
            onclick={() => (filterQuery = '')}
            aria-label="Clear directory filter"
            class="absolute right-1.5 text-[#7c8798] hover:text-[#f1f5f9]"
          >
            <X size={11} aria-hidden="true" />
          </button>
        {/if}
      </div>
    </div>
    <div role="group" aria-label="Sort directory entries" class="flex items-center gap-1 text-[11.5px]">
      <span class="text-[#7c8798] mr-1">Sort:</span>
      <button
        type="button"
        onclick={() => (sortBy = 'physical')}
        class="px-2 py-0.5 rounded transition-colors {sortBy === 'physical' ? 'bg-[#1b1f27] text-[#f1f5f9] font-medium' : 'text-[#7c8798] hover:text-[#a1aab8]'}"
      >
        Physical
      </button>
      <button
        type="button"
        onclick={() => (sortBy = 'reclaimable')}
        class="px-2 py-0.5 rounded transition-colors {sortBy === 'reclaimable' ? 'bg-[#1b1f27] text-[#f1f5f9] font-medium' : 'text-[#7c8798] hover:text-[#a1aab8]'}"
      >
        True Reclaim
      </button>
      <button
        type="button"
        onclick={() => (sortBy = 'age')}
        class="px-2 py-0.5 rounded transition-colors {sortBy === 'age' ? 'bg-[#1b1f27] text-[#f1f5f9] font-medium' : 'text-[#7c8798] hover:text-[#a1aab8]'}"
      >
        Oldest
      </button>
    </div>
  </div>

  <!-- Column Header Row -->
  <div class="flex items-center gap-2.5 px-3.5 py-1.5 border-b border-white/[0.05] bg-[#0d0f12]/60 text-[11px] font-medium text-[#7c8798] shrink-0">
    <span class="w-4 shrink-0"></span>
    <span class="flex-1 min-w-0">Name</span>
    <span class="w-[74px] text-center shrink-0">Tier</span>
    <span class="w-[68px] text-right shrink-0">Modified</span>
    <span class="w-[86px] text-right shrink-0">Physical</span>
    <span class="w-[68px] text-right shrink-0">Queue</span>
  </div>

  <!-- Virtualized Table Body -->
  <div
    bind:this={scrollEl}
    role="grid"
    aria-label="Directory entries"
    class="flex-1 min-h-0 overflow-y-auto relative"
    onscroll={(e) => (scrollTop = e.currentTarget.scrollTop)}
  >
    {#if rows.length === 0 && !dfStore.scanning}
      <div class="h-full flex items-center justify-center text-[12.5px] text-[#7c8798]">
        No entries found in this directory.
      </div>
    {:else}
      <div style="height: {totalHeight}px; position: relative;">
        {#each visibleRows as row, i (row.id + '-' + (startIdx + i))}
          {@const top = (startIdx + i) * ROW_H}
          {@const tm = tierMeta(row.riskTier)}
          {@const isSel = dfStore.selectedNode?.path === row.path && dfStore.selectedNode?.name === row.name}
          {@const staged = Boolean(dfStore.stagedMap[`node-${row.id}`])}
          <div
            style="position: absolute; top: {top}px; left: 0; right: 0; height: {ROW_H}px;"
            class="flex items-center gap-2.5 px-3.5 border-b border-white/[0.04] text-[12.5px] cursor-pointer transition-colors
              {isSel ? 'bg-[#1b1f27]' : 'hover:bg-white/[0.03]'}"
            onclick={() => handleRowClick(row)}
            ondblclick={() => row.isDir && dfStore.drillInto(row)}
            role="row"
            aria-selected={isSel}
            tabindex="0"
            onkeydown={(e) => handleRowKeydown(e, row, startIdx + i)}
          >
            {#if row.isDir}
              <Folder size={15} aria-hidden="true" class="text-[#60a5fa] shrink-0" />
            {:else}
              <File size={15} aria-hidden="true" class="text-[#7c8798] shrink-0" />
            {/if}

            <div class="min-w-0 flex-1 flex items-center gap-2">
              <span class="truncate text-[#f1f5f9] font-medium">{row.name}</span>
              {#if row.isDataless}
                <Cloud size={12} aria-label="iCloud placeholder" class="text-[#60a5fa] shrink-0" />
              {/if}
              {#if row.hardlinkCount > 1}
                <Link2 size={12} aria-label="Hardlinked extents" class="text-[#60a5fa] shrink-0" />
              {/if}
            </div>

            <div class="w-[74px] flex justify-center shrink-0">
              <span
                class="mono text-[10px] font-medium px-1.5 py-0.5 rounded border"
                style="color: {tm.color}; background: {tm.bg}; border-color: {tm.border};"
              >
                {tm.label}
              </span>
            </div>

            <span class="mono text-[11.5px] text-[#a1aab8] w-[68px] text-right shrink-0">
              {formatRelativeAge(row.mtimeUnix)}
            </span>

            <span class="mono text-[12px] font-medium text-[#f1f5f9] w-[86px] text-right shrink-0">
              {formatBytes(row.physicalBytes, dfStore.unitMode)}
            </span>

            <div class="w-[68px] flex justify-end shrink-0">
              <button
                type="button"
                onclick={(e) => { e.stopPropagation(); dfStore.stageNode(row); }}
                disabled={row.riskTier === 'protected' || Boolean(row.isAggregate) || row.category === 'Aggregated Small Items' || staged}
                aria-label={row.isAggregate || row.category === 'Aggregated Small Items'
                  ? `${row.name} cannot be staged directly`
                  : staged
                    ? `${row.name} staged`
                    : `Stage ${row.name} for cleanup`}
                class="inline-flex items-center gap-1 px-2 py-1 rounded text-[11px] font-medium border transition-colors
                  {staged
                    ? 'bg-[#34d399]/15 text-[#34d399] border-[#34d399]/35'
                    : 'bg-[#1b1f27] text-[#f1f5f9] border-white/[0.1] hover:bg-[#222732]'}"
              >
                {#if staged}
                  <Check size={11} aria-hidden="true" />
                  <span>Added</span>
                {:else}
                  <Plus size={11} aria-hidden="true" />
                  <span>Stage</span>
                {/if}
              </button>
            </div>
          </div>
        {/each}
      </div>
    {/if}
  </div>
</section>
