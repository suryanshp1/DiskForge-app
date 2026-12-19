<script lang="ts">
  import { Activity, Cpu, History, RefreshCw, RotateCcw, Thermometer } from '@lucide/svelte';
  import { dfStore } from '../state.svelte';
  import { formatBytes, formatTimestamp } from '../format';

  let unit = $derived(dfStore.unitMode);
  let smart = $derived(dfStore.smartHealth);
  let growth = $derived(dfStore.growth);
  let hoveredIdx = $state<number | null>(null);

  const W = 560;
  const H = 128;
  const PAD_X = 10;
  const PAD_TOP = 14;
  const PAD_BOT = 18;

  let chartGeometry = $derived.by(() => {
    if (growth.length === 0) return null;
    const vals = growth.map((g) => g.usedBytes);
    const min = Math.min(...vals);
    const max = Math.max(...vals);
    const span = Math.max(1, max - min);
    const plotW = W - PAD_X * 2;
    const plotH = H - PAD_TOP - PAD_BOT;

    const pts = growth.map((g, idx) => {
      const x = growth.length === 1 ? PAD_X + plotW / 2 : PAD_X + (idx / (growth.length - 1)) * plotW;
      const y = PAD_TOP + plotH - ((g.usedBytes - min) / span) * plotH;
      return { x, y, point: g };
    });

    const linePath = pts.map((p, i) => `${i === 0 ? 'M' : 'L'} ${p.x.toFixed(1)} ${p.y.toFixed(1)}`).join(' ');
    const areaPath = `${linePath} L ${pts[pts.length - 1].x.toFixed(1)} ${(PAD_TOP + plotH).toFixed(1)} L ${pts[0].x.toFixed(1)} ${(PAD_TOP + plotH).toFixed(1)} Z`;

    return { pts, linePath, areaPath, min, max, plotH };
  });
</script>

<div class="p-5 space-y-5 overflow-y-auto flex-1">
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div>
      <h2 class="text-[17px] font-semibold tracking-tight text-[#f1f5f9] m-0">Storage Velocity, NVMe S.M.A.R.T. & Audit Ledger</h2>
      <p class="text-[12.5px] text-[#a1aab8] m-0 mt-0.5">
        Daily SQLite volume snapshots, projected days-until-full, hardware SSD wear/temperature, and Trash-first audit history.
      </p>
    </div>
    <button
      type="button"
      onclick={() => dfStore.loadGrowthAndHealth()}
      disabled={dfStore.loadingHealth}
      class="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-[12px] font-medium transition-colors
        bg-[#1b1f27] text-[#f1f5f9] border border-white/[0.1] hover:bg-[#222732]"
    >
      <RefreshCw size={13} aria-hidden="true" class={dfStore.loadingHealth ? 'animate-spin text-[#34d399]' : 'text-[#a1aab8]'} />
      <span>Refresh Telemetry</span>
    </button>
  </div>

  <!-- Hardware NVMe & Growth Forecast Grid -->
  <div class="grid grid-cols-1 lg:grid-cols-3 gap-3.5">
    <div class="panel p-4 space-y-3">
      <div class="flex items-center gap-2 text-[11.5px] font-semibold text-[#a1aab8] uppercase tracking-wider">
        <Cpu size={14} aria-hidden="true" class="text-[#34d399]" />
        <span>SSD Hardware Telemetry</span>
      </div>
      {#if smart}
        <div class="text-[14.5px] font-semibold text-[#f1f5f9]">{smart.modelName}</div>
        <div class="grid grid-cols-2 gap-2.5 text-[12px]">
          <div class="panel-well px-3 py-2">
            <div class="text-[10.5px] text-[#7c8798]">S.M.A.R.T.</div>
            <div class="mono font-semibold text-[#34d399] mt-0.5">{smart.smartStatus}</div>
          </div>
          <div class="panel-well px-3 py-2">
            <div class="text-[10.5px] text-[#7c8798]">Protocol / TRIM</div>
            <div class="mono text-[#f1f5f9] truncate mt-0.5" title={smart.protocol}>{smart.protocol}</div>
          </div>
          <div class="panel-well px-3 py-2 flex items-center justify-between">
            <span class="text-[#a1aab8] inline-flex items-center gap-1">
              <Thermometer size={12} aria-hidden="true" class="text-[#7c8798]" />Temp
            </span>
            <span class="mono font-medium text-[#f1f5f9]">{smart.temperatureC > 0 ? `${smart.temperatureC}°C` : 'N/A'}</span>
          </div>
          <div class="panel-well px-3 py-2">
            <div class="flex items-center justify-between">
              <span class="text-[#a1aab8]">Wear</span>
              <span class="mono font-medium text-[#f1f5f9]">{smart.wearUsedPercent}%</span>
            </div>
            <div class="h-1.5 rounded-full bg-[#15181e] mt-1.5 overflow-hidden">
              <div
                style="width: {Math.min(100, Math.max(2, smart.wearUsedPercent))}%"
                class="h-full rounded-full {smart.wearUsedPercent > 80 ? 'bg-[#f87171]' : 'bg-[#34d399]'}"
              ></div>
            </div>
          </div>
        </div>
      {:else if dfStore.loadingHealth}
        <div class="space-y-2">
          <div class="skeleton h-5 w-44"></div>
          <div class="skeleton h-20 w-full"></div>
        </div>
      {/if}
    </div>

    <div class="panel p-4 lg:col-span-2 flex flex-col justify-between">
      <div class="flex flex-wrap items-center justify-between gap-2 mb-2.5">
        <div class="flex items-center gap-2 text-[11.5px] font-semibold text-[#a1aab8] uppercase tracking-wider">
          <Activity size={14} aria-hidden="true" class="text-[#60a5fa]" />
          <span>Storage Growth Velocity ({growth.length} snapshots)</span>
        </div>
        <div class="mono text-[12px]">
          {#if hoveredIdx !== null && growth[hoveredIdx]}
            {@const pt = growth[hoveredIdx]}
            <span class="text-[#f1f5f9]">
              {pt.dateStr}: {formatBytes(pt.usedBytes, unit)} used · {formatBytes(pt.freeBytes, unit)} free
            </span>
          {:else if smart}
            {#if smart.daysUntilFull > 0}
              <span class="text-[#fbbf24]">Forecast: ~{smart.daysUntilFull} days until full</span>
            {:else}
              <span class="text-[#34d399]">Stable / Reclaiming Trend</span>
            {/if}
          {/if}
        </div>
      </div>

      <div class="panel-well px-3 py-2.5 h-[146px] flex flex-col justify-center">
        {#if chartGeometry && growth.length >= 2}
          <div class="relative w-full h-full flex items-center">
            <div class="flex flex-col justify-between h-full py-2 pr-2.5 mono text-[10px] text-[#7c8798] shrink-0 text-right">
              <span>{formatBytes(chartGeometry.max, unit, 1)}</span>
              <span>{formatBytes(chartGeometry.min, unit, 1)}</span>
            </div>
            <svg viewBox="0 0 {W} {H}" class="w-full h-full overflow-visible" role="img" aria-label="Storage used trend chart">
              <defs>
                <linearGradient id="dfVelocityFill" x1="0" y1="0" x2="0" y2="1">
                  <stop offset="0%" stop-color="#60a5fa" stop-opacity="0.28" />
                  <stop offset="100%" stop-color="#60a5fa" stop-opacity="0.0" />
                </linearGradient>
              </defs>
              <!-- Subtle horizontal gridlines -->
              {#each [0, 0.5, 1] as frac}
                {@const gy = PAD_TOP + chartGeometry.plotH * frac}
                <line x1={PAD_X} y1={gy} x2={W - PAD_X} y2={gy} stroke="rgba(255,255,255,0.06)" stroke-dasharray="3 3" />
              {/each}

              <path d={chartGeometry.areaPath} fill="url(#dfVelocityFill)" />
              <path d={chartGeometry.linePath} fill="none" stroke="#60a5fa" stroke-width="2" stroke-linejoin="round" stroke-linecap="round" />

              {#each chartGeometry.pts as pt, idx}
                {#if hoveredIdx === idx}
                  <line
                    x1={pt.x}
                    y1={PAD_TOP}
                    x2={pt.x}
                    y2={PAD_TOP + chartGeometry.plotH}
                    stroke="rgba(255,255,255,0.22)"
                    stroke-width="1"
                  />
                {/if}
                <circle
                  cx={pt.x}
                  cy={pt.y}
                  r={hoveredIdx === idx ? 4.5 : 2.5}
                  fill={hoveredIdx === idx ? '#34d399' : '#60a5fa'}
                  stroke="#090b0e"
                  stroke-width="1.5"
                />
                <!-- Wide invisible hover hit-zone -->
                <rect
                  x={pt.x - 12}
                  y={0}
                  width="24"
                  height={H}
                  fill="transparent"
                  class="cursor-crosshair"
                  role="presentation"
                  onmouseenter={() => (hoveredIdx = idx)}
                  onmouseleave={() => (hoveredIdx = null)}
                />
              {/each}
            </svg>
          </div>
          <div class="flex justify-between mono text-[10px] text-[#7c8798] pl-12">
            <span>{growth[0].dateStr}</span>
            <span>{growth[growth.length - 1].dateStr}</span>
          </div>
        {:else}
          <div class="text-[12px] text-[#a1aab8] text-center px-4 leading-relaxed">
            Initial volume snapshot recorded in <code>~/Library/Application Support/DiskForge/history.db</code>.
            Daily deltas plot automatically once multiple snapshots accumulate.
          </div>
        {/if}
      </div>
    </div>
  </div>

  <!-- 30-Day Audit History Ledger -->
  <section class="panel overflow-hidden">
    <div class="px-4 py-3 border-b border-white/[0.065] bg-[#111318] flex items-center justify-between">
      <div class="flex items-center gap-2">
        <History size={15} aria-hidden="true" class="text-[#34d399]" />
        <h3 class="text-[13px] font-semibold text-[#f1f5f9] m-0">30-Day Local Audit Ledger ({dfStore.history.length})</h3>
      </div>
      <span class="mono text-[11px] text-[#7c8798]">SQLite history.db</span>
    </div>

    {#if dfStore.history.length === 0}
      <div class="p-6 text-center text-[#7c8798] text-[12.5px]">
        No cleanups executed yet. Every Trash move and CLI prune records pre/post physical free deltas here.
      </div>
    {:else}
      <div class="divide-y divide-white/[0.045]">
        {#each dfStore.history as h (h.id)}
          <div class="px-4 py-3 flex items-center justify-between gap-3 text-[12px] hover:bg-white/[0.02]">
            <div class="min-w-0 flex-1">
              <div class="flex items-center gap-2">
                <span class="font-semibold text-[#f1f5f9]">{h.title}</span>
                <span class="mono text-[10px] px-1.5 py-0.5 rounded bg-white/[0.06] text-[#a1aab8]">
                  {h.actionType.toUpperCase()}
                </span>
                {#if h.restorable}
                  <span class="mono text-[10px] px-1.5 py-0.5 rounded bg-[#34d399]/12 text-[#34d399] inline-flex items-center gap-1">
                    <RotateCcw size={10} aria-hidden="true" />
                    Finder Put Back
                  </span>
                {/if}
              </div>
              <div class="mono text-[11px] text-[#7c8798] truncate mt-0.5">{h.path}</div>
            </div>
            <div class="text-right shrink-0">
              <div class="mono text-[#34d399] font-semibold">+{formatBytes(h.reclaimedBytes, unit)}</div>
              <div class="mono text-[10.5px] text-[#7c8798]">{formatTimestamp(h.timestampUnix)}</div>
            </div>
          </div>
        {/each}
      </div>
    {/if}
  </section>
</div>
