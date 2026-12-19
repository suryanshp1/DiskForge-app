<script lang="ts">
  import { Container, ExternalLink, PackageOpen, RefreshCw, ShieldCheck } from '@lucide/svelte';
  import { onMount } from 'svelte';
  import { api } from '../api';
  import { formatBytes } from '../format';
  import type { CleanCandidate, ContainerRuntimeStatus, VolumeMetrics } from '../types';
  import BrandMark from './BrandMark.svelte';

  let vol = $state<VolumeMetrics | null>(null);
  let containers = $state<ContainerRuntimeStatus[]>([]);
  let safeItems = $state<CleanCandidate[]>([]);
  let clutterInstallers = $state<CleanCandidate[]>([]);
  let unit = $state<'gb' | 'gib'>('gb');
  let cleaning = $state(false);
  let statusMsg = $state<string | null>(null);

  let safeBytes = $derived(safeItems.reduce((s, c) => s + c.trueReclaimableBytes, 0));
  let installerBytes = $derived(clutterInstallers.reduce((s, c) => s + c.trueReclaimableBytes, 0));
  let activeContainers = $derived(containers.filter((c) => c.installed && c.physicalHostBytes > 0));

  async function refresh() {
    try {
      const [v, cts, clutter] = await Promise.all([
        api.getVolumeMetrics('/'),
        api.getContainers(),
        api.getClutterCandidates(7).catch(() => [] as CleanCandidate[]),
      ]);
      vol = v;
      containers = cts ?? [];
      clutterInstallers = (clutter ?? []).filter((c) => c.riskTier === 'safe');
    } catch (e) {
      console.error(e);
    }
  }

  async function trashOldInstallers() {
    if (clutterInstallers.length === 0) return;
    cleaning = true;
    statusMsg = 'Moving stale installers to Trash…';
    try {
      const mf = await api.previewCleanup(clutterInstallers);
      if (!mf.items || mf.items.length === 0) {
        statusMsg = 'Stale installers already removed or protected.';
      } else {
        const res = await api.executeCleanupManifest(mf, false);
        statusMsg = `Trashed ${res.succeeded} installer(s) · ${formatBytes(Math.max(0, res.reclaimedBytes), unit)} freed`;
        await refresh();
      }
    } catch (e) {
      statusMsg = `Error: ${e}`;
    } finally {
      cleaning = false;
    }
  }

  async function runQuickProbeAndClean() {
    cleaning = true;
    statusMsg = 'Checking safe caches…';
    try {
      const dev = (await api.getDevCandidates()) ?? [];
      const safe = dev.filter((c) => c.riskTier === 'safe' && !c.runningProcess);
      safeItems = safe;
      if (safe.length === 0) {
        statusMsg = 'No idle safe caches over 1 MB.';
      } else {
        const mf = await api.previewCleanup(safe);
        if (!mf.items || mf.items.length === 0) {
          statusMsg = 'Selected caches are already removed or protected.';
        } else {
          const res = await api.executeCleanupManifest(mf, false);
          statusMsg = `Reclaimed ${formatBytes(Math.max(0, res.reclaimedBytes), unit)} (${res.succeeded} items)`;
          await refresh();
        }
      }
    } catch (e) {
      statusMsg = `Error: ${e}`;
    } finally {
      cleaning = false;
    }
  }

  onMount(() => {
    refresh();
    const id = setInterval(refresh, 15000);
    return () => clearInterval(id);
  });
</script>

<div class="h-screen w-screen p-3.5 flex flex-col justify-between gap-2.5 text-[#f1f5f9] bg-[#111318]/95 backdrop-blur-xl border border-white/[0.12] rounded-xl shadow-[inset_0_1px_0_rgba(255,255,255,0.08)]">
  <div class="space-y-2.5 flex-1 min-h-0 overflow-y-auto">
    <!-- Top HUD Bar -->
    <div class="flex items-center justify-between">
      <div class="flex items-center gap-2">
        <BrandMark size={16} class="text-[#a1aab8]" />
        <span class="text-[12.5px] font-semibold tracking-tight text-[#f1f5f9]">DiskForge</span>
        <span class="mono text-[10px] px-1.5 py-0.5 rounded bg-white/[0.06] text-[#a1aab8]">⌘⇧D</span>
      </div>
      <div class="flex items-center gap-1.5">
        <button
          type="button"
          onclick={() => (unit = unit === 'gb' ? 'gib' : 'gb')}
          aria-label="Toggle GB or GiB units"
          class="mono text-[10.5px] px-2 py-0.5 rounded bg-white/[0.06] text-[#a1aab8] hover:text-[#f1f5f9] transition-colors"
        >
          {unit.toUpperCase()}
        </button>
        <button
          type="button"
          onclick={refresh}
          aria-label="Refresh HUD metrics"
          class="p-1.5 rounded hover:bg-white/[0.08] text-[#a1aab8] hover:text-[#f1f5f9] transition-colors"
        >
          <RefreshCw size={12} aria-hidden="true" />
        </button>
      </div>
    </div>

    <!-- Physically Free vs Purgeable Meter -->
    <div class="panel-well p-3 space-y-2.5">
      <div class="flex items-baseline justify-between">
        <div>
          <div class="text-[11px] font-medium text-[#a1aab8]">Physically Free</div>
          <div class="mono text-[22px] font-semibold tracking-tight text-[#f1f5f9]">
            {vol ? formatBytes(vol.physicallyFreeBytes, unit) : '—'}
          </div>
        </div>
        <div class="text-right">
          <div class="text-[11px] font-medium text-[#a1aab8]">Purgeable</div>
          <div class="mono text-[15px] font-semibold text-[#60a5fa]">
            {vol ? formatBytes(vol.purgeableBytes, unit) : '—'}
          </div>
        </div>
      </div>

      {#if vol && vol.totalBytes > 0}
        {@const freePct = (vol.physicallyFreeBytes / vol.totalBytes) * 100}
        {@const purgPct = (vol.purgeableBytes / vol.totalBytes) * 100}
        <div class="h-2 rounded-full bg-[#090b0e] border border-white/[0.08] overflow-hidden flex">
          <div style="width: {Math.max(2, 100 - freePct - purgPct)}%" class="bg-[#363e4d]"></div>
          <div style="width: {purgPct}%" class="bg-[#60a5fa]"></div>
        </div>
        <div class="flex justify-between mono text-[10.5px] text-[#7c8798]">
          <span class="text-[#34d399]">{vol.freePercent.toFixed(1)}% free</span>
          <span>Finder Avail: {formatBytes(vol.availableBytes, unit)}</span>
        </div>
      {/if}
    </div>

    <!-- Container Footprint -->
    <div class="panel-well p-3 space-y-2">
      <div class="flex items-center gap-1.5 text-[11px] font-medium text-[#a1aab8]">
        <Container size={12} aria-hidden="true" class="text-[#60a5fa]" />
        <span>Container VM Disks</span>
      </div>
      {#if activeContainers.length === 0}
        <div class="text-[12px] text-[#7c8798]">No active container disk images detected.</div>
      {:else}
        {#each activeContainers as ct (ct.runtime)}
          <div class="flex items-center justify-between text-[12px]">
            <span class="text-[#f1f5f9] font-medium">{ct.displayName}</span>
            <span class="mono text-[#a1aab8]">
              {formatBytes(ct.physicalHostBytes, unit)}
              {#if ct.slackBytes > 0}
                <span class="text-[#fbbf24]">({formatBytes(ct.slackBytes, unit)} slack)</span>
              {/if}
            </span>
          </div>
        {/each}
      {/if}
    </div>

    <!-- Stale Downloads & Installers -->
    <div class="panel-well p-3 space-y-1.5">
      <div class="flex items-center justify-between text-[11px] font-medium text-[#a1aab8]">
        <span class="flex items-center gap-1.5">
          <PackageOpen size={12} aria-hidden="true" class="text-[#34d399]" />
          <span>Old Downloads (.dmg/.pkg)</span>
        </span>
        {#if clutterInstallers.length > 0}
          <span class="mono text-[#34d399] font-semibold">
            {clutterInstallers.length} · {formatBytes(installerBytes, unit)}
          </span>
        {/if}
      </div>
      {#if clutterInstallers.length === 0}
        <div class="text-[12px] text-[#7c8798]">No stale installers (7d+) in Downloads.</div>
      {:else}
        <div class="flex items-center justify-between gap-2 text-[11.5px]">
          <span class="text-[#f1f5f9] truncate">{clutterInstallers[0].title}</span>
          <button
            type="button"
            onclick={trashOldInstallers}
            disabled={cleaning}
            class="mono shrink-0 px-2 py-0.5 rounded bg-[#34d399]/15 text-[#34d399] border border-[#34d399]/35 hover:bg-[#34d399]/25 transition-colors"
          >
            Trash All
          </button>
        </div>
      {/if}
    </div>

    {#if statusMsg}
      <div aria-live="polite" class="mono text-[11px] text-[#34d399] bg-[#34d399]/10 border border-[#34d399]/25 rounded-lg px-2.5 py-2">
        {statusMsg}
      </div>
    {/if}
  </div>

  <!-- Footer Actions -->
  <div class="space-y-2 pt-2.5 border-t border-white/[0.08]">
    <button
      type="button"
      onclick={runQuickProbeAndClean}
      disabled={cleaning}
      class="w-full flex items-center justify-center gap-1.5 py-2 px-3 rounded-lg text-[12.5px] font-semibold transition-colors
        bg-[#34d399] text-[#090b0e] hover:bg-[#4adeaa]"
    >
      <ShieldCheck size={14} aria-hidden="true" />
      <span>{cleaning ? 'Cleaning Safe Caches…' : safeBytes > 0 ? `Safe Clean (${formatBytes(safeBytes, unit)})` : 'Scan & Clean Safe Caches'}</span>
    </button>

    <button
      type="button"
      onclick={() => api.openDashboardFromHud()}
      class="w-full flex items-center justify-center gap-1.5 py-1.5 px-3 rounded-lg text-[12px] font-medium transition-colors
        bg-white/[0.05] hover:bg-white/[0.09] text-[#f1f5f9] border border-white/[0.1]"
    >
      <ExternalLink size={12} aria-hidden="true" />
      <span>Open Full Dashboard</span>
    </button>
  </div>
</div>
