<script lang="ts">
  import { Check, Cloud, Copy, Eye, FolderOpen, Globe, HardDriveDownload, Info, Link2, Plus, ShieldBan } from '@lucide/svelte';
  import { dfStore } from '../state.svelte';
  import { api } from '../api';
  import { formatBytes, formatRelativeAge, tierMeta } from '../format';

  let node = $derived(dfStore.selectedNode);
  let nodeMeta = $derived(dfStore.selectedNodeMeta);
  let unit = $derived(dfStore.unitMode);
  let meta = $derived(node ? tierMeta(node.riskTier) : null);
  let alreadyStaged = $derived(node ? Boolean(dfStore.stagedMap[`node-${node.id}`]) : false);
  let copiedPath = $state(false);

  async function copyPath(p: string) {
    try {
      await navigator.clipboard.writeText(p);
      copiedPath = true;
      setTimeout(() => (copiedPath = false), 1600);
    } catch {
      // Clipboard may be restricted in some environments
    }
  }
</script>

<aside class="w-[312px] shrink-0 border-l border-white/[0.075] bg-[#111318] flex flex-col overflow-y-auto" aria-label="Node inspector">
  <div class="px-4 py-3 border-b border-white/[0.065] flex items-center justify-between shrink-0">
    <span class="text-[11.5px] font-semibold tracking-[0.04em] uppercase text-[#a1aab8]">Node Inspector</span>
    {#if meta}
      <span
        class="mono text-[10.5px] font-medium px-2 py-0.5 rounded border"
        style="color: {meta.color}; background: {meta.bg}; border-color: {meta.border};"
      >
        {meta.label}
      </span>
    {/if}
  </div>

  {#if node}
    <div class="p-4 space-y-4">
      <!-- Name + Copyable Path -->
      <div>
        <h2 class="text-[14.5px] font-semibold text-[#f1f5f9] break-words m-0">{node.name}</h2>
        <div class="mt-1.5 flex items-start justify-between gap-2">
          <div class="mono text-[11px] text-[#7c8798] break-all leading-relaxed">{node.path}</div>
          <button
            type="button"
            onclick={() => copyPath(node.path)}
            aria-label="Copy file path"
            title="Copy path"
            class="p-1 rounded hover:bg-white/[0.08] text-[#a1aab8] hover:text-[#f1f5f9] shrink-0 transition-colors"
          >
            {#if copiedPath}
              <Check size={12} class="text-[#34d399]" aria-hidden="true" />
            {:else}
              <Copy size={12} aria-hidden="true" />
            {/if}
          </button>
        </div>
      </div>

      <!-- APFS Accounting Truth Card -->
      <div class="panel-well p-3.5 space-y-2.5">
        <div class="flex items-baseline justify-between">
          <span class="text-[12px] font-medium text-[#34d399]">True Reclaimable</span>
          <span class="mono text-[17px] font-semibold text-[#34d399]">{formatBytes(node.trueReclaimableBytes, unit)}</span>
        </div>

        <div class="pt-2 border-t border-white/[0.06] space-y-1.5 text-[12px]">
          <div class="flex items-center justify-between">
            <span class="text-[#a1aab8]">Physical On-Disk</span>
            <span class="mono font-medium text-[#f1f5f9]">{formatBytes(node.physicalBytes, unit)}</span>
          </div>
          <div class="flex items-center justify-between">
            <span class="text-[#a1aab8]">Logical Size</span>
            <span class="mono text-[#a1aab8]">{formatBytes(node.logicalBytes, unit)}</span>
          </div>
        </div>

        {#if node.trueReclaimableBytes < node.physicalBytes && node.physicalBytes > 0}
          <div class="text-[11.5px] text-[#dbeafe] bg-[#60a5fa]/10 border border-[#60a5fa]/25 rounded-md p-2.5 mt-1 leading-relaxed">
            Hardlinks or APFS clones share underlying extents. Removing this path alone frees only
            <span class="mono font-semibold">{formatBytes(node.trueReclaimableBytes, unit)}</span>.
          </div>
        {/if}
      </div>

      <!-- Metadata Grid -->
      <div class="grid grid-cols-2 gap-2 text-[12px]">
        <div class="panel-well px-3 py-2">
          <div class="text-[10.5px] text-[#7c8798]">Category</div>
          <div class="text-[#f1f5f9] font-medium truncate mt-0.5" title={node.category}>{node.category}</div>
        </div>
        <div class="panel-well px-3 py-2">
          <div class="text-[10.5px] text-[#7c8798]">Modified</div>
          <div class="mono text-[#f1f5f9] mt-0.5">{formatRelativeAge(node.mtimeUnix)}</div>
        </div>
        {#if node.hardlinkCount > 1}
          <div class="panel-well px-3 py-2 flex items-center gap-1.5 text-[#60a5fa]">
            <Link2 size={13} aria-hidden="true" />
            <span class="mono text-[11.5px]">{node.hardlinkCount} hardlinks</span>
          </div>
        {/if}
        {#if node.cloneCount > 1}
          <div class="panel-well px-3 py-2 flex items-center gap-1.5 text-[#34d399]">
            <HardDriveDownload size={13} aria-hidden="true" />
            <span class="mono text-[11.5px]">{node.cloneCount} APFS clones</span>
          </div>
        {/if}
        {#if node.isDataless}
          <div class="col-span-2 panel-well px-3 py-2 flex items-center gap-2 text-[#60a5fa]">
            <Cloud size={14} aria-hidden="true" />
            <span class="text-[11.5px]">Evicted iCloud placeholder (0 B local)</span>
          </div>
        {/if}
      </div>

      <!-- Download Provenance ("Downloaded From") -->
      {#if nodeMeta && nodeMeta.path === node.path && (nodeMeta.provenance.sourceLabel || nodeMeta.provenance.agent || nodeMeta.provenance.originHost)}
        <div class="panel-well p-3 space-y-1.5">
          <div class="flex items-center gap-1.5 text-[11.5px] font-medium text-[#f1f5f9]">
            <Globe size={13} aria-hidden="true" class="text-[#34d399]" />
            <span>Downloaded From</span>
          </div>
          <div class="flex flex-wrap items-center gap-1.5">
            {#if nodeMeta.provenance.sourceLabel}
              <span class="mono text-[11px] font-medium px-2 py-0.5 rounded bg-[#34d399]/12 text-[#34d399] border border-[#34d399]/30">
                {nodeMeta.provenance.sourceLabel}
              </span>
            {/if}
            {#if nodeMeta.provenance.agent && nodeMeta.provenance.agent !== nodeMeta.provenance.sourceLabel}
              <span class="mono text-[11px] px-2 py-0.5 rounded bg-white/[0.05] text-[#a1aab8] border border-white/[0.08]">
                via {nodeMeta.provenance.agent}
              </span>
            {/if}
          </div>
          {#if nodeMeta.provenance.originHost}
            <div class="mono text-[10.5px] text-[#7c8798] truncate" title={nodeMeta.provenance.originUrl ?? nodeMeta.provenance.originHost}>
              {nodeMeta.provenance.originHost}
            </div>
          {/if}
        </div>
      {/if}

      <!-- Plain-English Rebuild Explanation -->
      <div class="panel-well p-3.5 space-y-1.5">
        <div class="flex items-center gap-1.5 text-[11.5px] font-medium text-[#f1f5f9]">
          <Info size={13} aria-hidden="true" class="text-[#60a5fa]" />
          <span>Safety & Rebuild Impact</span>
        </div>
        <p class="text-[12px] text-[#a1aab8] m-0 leading-relaxed">{node.rebuildNote}</p>
      </div>

      <!-- Primary & Secondary Actions -->
      <div class="space-y-2 pt-1">
        {#if node.riskTier === 'protected'}
          <div class="flex items-center justify-center gap-2 py-2 px-3 rounded-lg bg-white/[0.04] border border-white/[0.08] text-[#94a3b8] text-[12px]">
            <ShieldBan size={14} aria-hidden="true" />
            <span>Protected by Safety Deny-List</span>
          </div>
        {:else if node.isAggregate || node.category === 'Aggregated Small Items'}
          <div class="flex items-center justify-center gap-2 py-2 px-3 rounded-lg bg-white/[0.04] border border-white/[0.08] text-[#a1aab8] text-[12px] text-center">
            <Info size={14} aria-hidden="true" class="shrink-0 text-[#60a5fa]" />
            <span>Aggregated small items — open parent in Finder</span>
          </div>
        {:else}
          <button
            type="button"
            onclick={() => dfStore.stageNode(node)}
            disabled={alreadyStaged}
            class="w-full flex items-center justify-center gap-1.5 py-2 px-3 rounded-lg text-[12.5px] font-semibold transition-colors
              {alreadyStaged
                ? 'bg-[#34d399]/15 text-[#34d399] border border-[#34d399]/35'
                : 'bg-[#34d399] text-[#090b0e] hover:bg-[#4adeaa]'}"
          >
            {#if alreadyStaged}
              <Check size={14} aria-hidden="true" />
              <span>Staged in Trash Queue</span>
            {:else}
              <Plus size={14} aria-hidden="true" />
              <span>Stage for Trash Cleanup</span>
            {/if}
          </button>
        {/if}

        <div class="grid {node.isDir ? 'grid-cols-3' : 'grid-cols-2'} gap-2">
          <button
            type="button"
            onclick={() => api.quickLookPreview(node.path)}
            title="Quick Look Preview (Space)"
            class="flex items-center justify-center gap-1.5 py-1.5 px-2 rounded-lg text-[12px] font-medium transition-colors
              bg-white/[0.04] hover:bg-white/[0.08] text-[#a1aab8] hover:text-[#f1f5f9] border border-white/[0.08]"
          >
            <Eye size={13} aria-hidden="true" />
            <span>Preview</span>
          </button>
          <button
            type="button"
            onclick={() => api.revealInFinder(node.path)}
            title="Reveal in Finder (⌘Return)"
            class="flex items-center justify-center gap-1.5 py-1.5 px-2 rounded-lg text-[12px] font-medium transition-colors
              bg-white/[0.04] hover:bg-white/[0.08] text-[#a1aab8] hover:text-[#f1f5f9] border border-white/[0.08]"
          >
            <FolderOpen size={13} aria-hidden="true" />
            <span>Finder</span>
          </button>
          {#if node.isDir}
            <button
              type="button"
              onclick={() => dfStore.drillInto(node)}
              class="flex items-center justify-center gap-1.5 py-1.5 px-2 rounded-lg text-[12px] font-medium transition-colors
                bg-white/[0.04] hover:bg-white/[0.08] text-[#a1aab8] hover:text-[#f1f5f9] border border-white/[0.08]"
            >
              <span>Drill →</span>
            </button>
          {/if}
        </div>
      </div>
    </div>
  {:else}
    <div class="p-6 text-center text-[#7c8798] text-[12.5px] leading-relaxed">
      Select any segment in the spatial map or row in the directory table to inspect APFS physical extents and safety metadata.
    </div>
  {/if}
</aside>
