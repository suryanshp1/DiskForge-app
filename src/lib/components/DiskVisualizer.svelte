<script lang="ts">
  import { ArrowUpLeft, ChevronRight, Disc, LayoutGrid } from '@lucide/svelte';
  import { onMount } from 'svelte';
  import { dfStore } from '../state.svelte';
  import { formatBytes, tierMeta } from '../format';
  import type { ScanNode } from '../types';

  let containerEl: HTMLDivElement | undefined = $state();
  let canvasEl: HTMLCanvasElement | undefined = $state();
  let hitCanvas: HTMLCanvasElement | null = null;
  let hitMap = new Map<number, ScanNode>();
  let hoveredNode = $state<ScanNode | null>(null);
  let width = $state(520);
  let height = $state(280);

  // Calibrated, non-garish segment palette
  const catPalette = [
    '#34d399', '#60a5fa', '#fbbf24', '#a78bfa', '#fb7185',
    '#2dd4bf', '#38bdf8', '#f59e0b', '#818cf8', '#4ade80',
  ];

  let topChildren = $derived.by(() => {
    const root = dfStore.scanTree;
    if (!root?.children) return [];
    return [...root.children]
      .filter((c) => c.physicalBytes > 0)
      .sort((a, b) => b.physicalBytes - a.physicalBytes)
      .slice(0, 7);
  });

  function hashColor(str: string): string {
    let h = 0;
    for (let i = 0; i < str.length; i++) {
      h = (h * 31 + str.charCodeAt(i)) | 0;
    }
    return catPalette[Math.abs(h) % catPalette.length];
  }

  function ageColor(mtimeUnix: number): string {
    if (!mtimeUnix) return '#7c8798';
    const days = (Date.now() / 1000 - mtimeUnix) / 86400;
    if (days < 7) return '#34d399';
    if (days < 30) return '#60a5fa';
    if (days < 90) return '#fbbf24';
    return '#f87171';
  }

  function baseColor(node: ScanNode): string {
    if (dfStore.colorMode === 'tier') return tierMeta(node.riskTier).color;
    if (dfStore.colorMode === 'category') return hashColor(node.category || node.name);
    return ageColor(node.mtimeUnix);
  }

  function adjustHexAlpha(hex: string, alpha: number): string {
    const clean = hex.replace('#', '');
    if (clean.length !== 6) return hex;
    const r = parseInt(clean.slice(0, 2), 16);
    const g = parseInt(clean.slice(2, 4), 16);
    const b = parseInt(clean.slice(4, 6), 16);
    return `rgba(${r}, ${g}, ${b}, ${alpha})`;
  }

  function nodeFill(node: ScanNode, depth: number, isHover: boolean, hasHover: boolean): string {
    const base = baseColor(node);
    if (isHover) return adjustHexAlpha(base, 0.95);
    const dimFactor = hasHover ? 0.42 : 1;
    const depthAlpha = depth === 1 ? 0.78 : 0.56;
    return adjustHexAlpha(base, depthAlpha * dimFactor);
  }

  function encodeID(id: number): string {
    const r = (id >> 16) & 0xff;
    const g = (id >> 8) & 0xff;
    const b = id & 0xff;
    return `rgb(${r},${g},${b})`;
  }

  function render() {
    const canvas = canvasEl;
    const root = dfStore.scanTree;
    if (!canvas || !root || width < 10 || height < 10) return;

    const dpr = window.devicePixelRatio || 1;
    canvas.width = Math.max(1, Math.floor(width * dpr));
    canvas.height = Math.max(1, Math.floor(height * dpr));

    if (!hitCanvas) {
      hitCanvas = document.createElement('canvas');
    }
    hitCanvas.width = Math.max(1, Math.floor(width));
    hitCanvas.height = Math.max(1, Math.floor(height));

    const ctx = canvas.getContext('2d');
    const hctx = hitCanvas.getContext('2d', { willReadFrequently: true });
    if (!ctx || !hctx) return;

    ctx.save();
    ctx.scale(dpr, dpr);
    ctx.clearRect(0, 0, width, height);

    hctx.clearRect(0, 0, width, height);
    hitMap.clear();

    if (dfStore.vizMode === 'sunburst') {
      drawSunburst(ctx, hctx, root);
    } else {
      drawTreemap(ctx, hctx, root);
    }

    ctx.restore();
  }

  function drawSunburst(ctx: CanvasRenderingContext2D, hctx: CanvasRenderingContext2D, root: ScanNode) {
    const cx = width / 2;
    const cy = height / 2;
    const maxR = Math.max(48, Math.min(width, height) * 0.45);
    const innerR = maxR * 0.36;
    const ring1W = (maxR - innerR) * 0.52;
    const ring2W = (maxR - innerR) * 0.44;

    // Subtle concentric caliper rings
    ctx.strokeStyle = 'rgba(255,255,255,0.05)';
    ctx.lineWidth = 1;
    [innerR - 4, innerR + ring1W, maxR + 3].forEach((r) => {
      ctx.beginPath();
      ctx.arc(cx, cy, r, 0, Math.PI * 2);
      ctx.stroke();
    });

    const total = Math.max(1, root.physicalBytes);
    const children = (root.children ?? []).filter((c) => c.physicalBytes > 0);
    const hasHover = Boolean(hoveredNode);
    let nextHitID = 1;

    // Center hub hit-test (step back up)
    const hubID = nextHitID++;
    hitMap.set(hubID, root);
    hctx.fillStyle = encodeID(hubID);
    hctx.beginPath();
    hctx.arc(cx, cy, innerR - 4, 0, Math.PI * 2);
    hctx.fill();

    // Draw machined center hub
    ctx.fillStyle = '#111318';
    ctx.beginPath();
    ctx.arc(cx, cy, innerR - 4, 0, Math.PI * 2);
    ctx.fill();
    ctx.strokeStyle = dfStore.breadcrumbs.length > 1 ? 'rgba(52, 211, 153, 0.45)' : 'rgba(255, 255, 255, 0.12)';
    ctx.lineWidth = 1.5;
    ctx.stroke();

    let angle = -Math.PI / 2;
    const gapAngle = 0.012;

    for (const c1 of children) {
      const span = (c1.physicalBytes / total) * (Math.PI * 2);
      if (span < 0.018) {
        angle += span;
        continue;
      }
      const a0 = angle + gapAngle / 2;
      const a1 = angle + span - gapAngle / 2;
      const r0 = innerR;
      const r1 = innerR + ring1W - 2;

      const isHov = hoveredNode?.path === c1.path && hoveredNode?.name === c1.name;
      const hid = nextHitID++;
      hitMap.set(hid, c1);

      drawArcSegment(
        ctx,
        cx,
        cy,
        r0,
        r1,
        a0,
        a1,
        nodeFill(c1, 1, isHov, hasHover),
        isHov ? '#f1f5f9' : '#0d0f12',
        isHov ? 1.8 : 1.2
      );
      drawArcSegment(hctx, cx, cy, r0, r1, a0, a1, encodeID(hid), encodeID(hid), 0);

      // Ring 2 (grandchildren)
      const gChildren = (c1.children ?? []).filter((g) => g.physicalBytes > 0);
      if (gChildren.length > 0 && span > 0.08) {
        let gAngle = a0;
        const c1Total = Math.max(1, c1.physicalBytes);
        for (const c2 of gChildren) {
          const gSpan = (c2.physicalBytes / c1Total) * (a1 - a0);
          if (gSpan < 0.014) {
            gAngle += gSpan;
            continue;
          }
          const ga0 = gAngle + 0.004;
          const ga1 = gAngle + gSpan - 0.004;
          const gr0 = innerR + ring1W + 2;
          const gr1 = gr0 + ring2W;
          const isHov2 = hoveredNode?.path === c2.path && hoveredNode?.name === c2.name;
          const hid2 = nextHitID++;
          hitMap.set(hid2, c2);

          drawArcSegment(
            ctx,
            cx,
            cy,
            gr0,
            gr1,
            ga0,
            ga1,
            nodeFill(c2, 2, isHov2, hasHover),
            isHov2 ? '#f1f5f9' : '#0d0f12',
            isHov2 ? 1.5 : 1
          );
          drawArcSegment(hctx, cx, cy, gr0, gr1, ga0, ga1, encodeID(hid2), encodeID(hid2), 0);

          gAngle += gSpan;
        }
      }

      angle += span;
    }

    // Center hub telemetry
    const focus = hoveredNode ?? root;
    ctx.textAlign = 'center';
    ctx.fillStyle = '#f1f5f9';
    ctx.font = '600 12.5px -apple-system, BlinkMacSystemFont, "SF Pro Text", sans-serif';
    const maxChars = Math.max(10, Math.floor(innerR / 4.5));
    const label = focus.name.length > maxChars ? focus.name.slice(0, maxChars - 1) + '…' : focus.name;
    ctx.fillText(label, cx, cy - 8);

    ctx.fillStyle = '#34d399';
    ctx.font = '600 13.5px "SF Mono", ui-monospace, monospace';
    ctx.fillText(formatBytes(focus.physicalBytes, dfStore.unitMode), cx, cy + 11);

    ctx.fillStyle = '#a1aab8';
    ctx.font = '500 10px "SF Mono", ui-monospace, monospace';
    const subText =
      !hoveredNode && dfStore.breadcrumbs.length > 1
        ? 'Click center for up'
        : focus.isDir
          ? `${focus.childCount || (focus.children?.length ?? 0)} items`
          : focus.category;
    ctx.fillText(subText, cx, cy + 27);
  }

  function drawArcSegment(
    ctx: CanvasRenderingContext2D,
    cx: number,
    cy: number,
    r0: number,
    r1: number,
    a0: number,
    a1: number,
    fill: string,
    stroke: string,
    lineW: number
  ) {
    ctx.beginPath();
    ctx.arc(cx, cy, r1, a0, a1, false);
    ctx.arc(cx, cy, r0, a1, a0, true);
    ctx.closePath();
    ctx.fillStyle = fill;
    ctx.fill();
    if (lineW > 0) {
      ctx.strokeStyle = stroke;
      ctx.lineWidth = lineW;
      ctx.stroke();
    }
  }

  function drawTreemap(ctx: CanvasRenderingContext2D, hctx: CanvasRenderingContext2D, root: ScanNode) {
    const pad = 10;
    const children = (root.children ?? []).filter((c) => c.physicalBytes > 0);
    if (children.length === 0) return;

    interface Rect { x: number; y: number; w: number; h: number; node: ScanNode }
    const rects: Rect[] = [];

    function layoutSlice(items: ScanNode[], x: number, y: number, w: number, h: number) {
      if (items.length === 0 || w <= 2 || h <= 2) return;
      const total = items.reduce((s, n) => s + n.physicalBytes, 0);
      if (total <= 0) return;

      if (items.length === 1) {
        rects.push({ x, y, w, h, node: items[0] });
        return;
      }

      let halfSum = 0;
      let splitIdx = 1;
      for (let i = 0; i < items.length - 1; i++) {
        halfSum += items[i].physicalBytes;
        splitIdx = i + 1;
        if (halfSum >= total / 2) break;
      }

      const leftItems = items.slice(0, splitIdx);
      const rightItems = items.slice(splitIdx);
      const ratio = halfSum / total;

      if (w >= h) {
        const lw = w * ratio;
        layoutSlice(leftItems, x, y, lw, h);
        layoutSlice(rightItems, x + lw, y, w - lw, h);
      } else {
        const lh = h * ratio;
        layoutSlice(leftItems, x, y, w, lh);
        layoutSlice(rightItems, x, y + lh, w, h - lh);
      }
    }

    layoutSlice(children, pad, pad, width - pad * 2, height - pad * 2);

    let nextHitID = 1;
    for (const r of rects) {
      const rx = r.x + 2;
      const ry = r.y + 2;
      const rw = Math.max(1, r.w - 4);
      const rh = Math.max(1, r.h - 4);

      const isHov = hoveredNode?.path === r.node.path && hoveredNode?.name === r.node.name;
      const hid = nextHitID++;
      hitMap.set(hid, r.node);

      const col = baseColor(r.node);
      ctx.fillStyle = adjustHexAlpha(col, isHov ? 0.30 : 0.16);
      ctx.strokeStyle = isHov ? '#f1f5f9' : adjustHexAlpha(col, 0.72);
      ctx.lineWidth = isHov ? 1.6 : 1;

      ctx.beginPath();
      ctx.roundRect(rx, ry, rw, rh, 6);
      ctx.fill();
      ctx.stroke();

      hctx.fillStyle = encodeID(hid);
      hctx.fillRect(rx, ry, rw, rh);

      if (rw > 72 && rh > 36) {
        ctx.save();
        ctx.beginPath();
        ctx.rect(rx + 6, ry + 4, rw - 12, rh - 8);
        ctx.clip();

        ctx.fillStyle = '#f1f5f9';
        ctx.font = '600 12px -apple-system, BlinkMacSystemFont, "SF Pro Text", sans-serif';
        ctx.fillText(r.node.name, rx + 8, ry + 19);

        if (rh > 48) {
          ctx.fillStyle = '#a1aab8';
          ctx.font = '500 10.5px "SF Mono", ui-monospace, monospace';
          ctx.fillText(formatBytes(r.node.physicalBytes, dfStore.unitMode), rx + 8, ry + 35);
        }
        ctx.restore();
      }
    }
  }

  function lookupAt(clientX: number, clientY: number): ScanNode | null {
    if (!canvasEl || !hitCanvas) return null;
    const rect = canvasEl.getBoundingClientRect();
    const x = Math.floor(clientX - rect.left);
    const y = Math.floor(clientY - rect.top);
    if (x < 0 || y < 0 || x >= hitCanvas.width || y >= hitCanvas.height) return null;
    const hctx = hitCanvas.getContext('2d', { willReadFrequently: true });
    if (!hctx) return null;
    const px = hctx.getImageData(x, y, 1, 1).data;
    if (px[3] === 0) return null;
    const id = (px[0] << 16) | (px[1] << 8) | px[2];
    return hitMap.get(id) ?? null;
  }

  function handlePointerMove(e: MouseEvent) {
    const hit = lookupAt(e.clientX, e.clientY);
    if (hit !== hoveredNode) {
      hoveredNode = hit;
      render();
    }
  }

  function handleClick(e: MouseEvent) {
    const hit = lookupAt(e.clientX, e.clientY);
    if (!hit) return;
    dfStore.selectNode(hit);
    if (hit.isAggregate) return;
    if (hit.isDir && hit.path !== dfStore.scanTree?.path) {
      dfStore.drillInto(hit);
    } else if (hit.path === dfStore.scanTree?.path && dfStore.breadcrumbs.length > 1) {
      const parent = dfStore.breadcrumbs[dfStore.breadcrumbs.length - 2];
      dfStore.drillInto(parent);
    }
  }

  function stepUp() {
    if (dfStore.breadcrumbs.length > 1) {
      dfStore.drillInto(dfStore.breadcrumbs[dfStore.breadcrumbs.length - 2]);
    }
  }

  onMount(() => {
    const obs = new ResizeObserver((entries) => {
      for (const ent of entries) {
        width = ent.contentRect.width;
        height = ent.contentRect.height;
      }
    });
    if (containerEl) obs.observe(containerEl);
    return () => obs.disconnect();
  });

  $effect(() => {
    void dfStore.scanTree;
    void dfStore.vizMode;
    void dfStore.colorMode;
    void dfStore.unitMode;
    void width;
    void height;
    render();
  });
</script>

<section class="panel flex flex-col overflow-hidden shrink-0">
  <!-- Toolbar -->
  <div class="px-3.5 py-2 border-b border-white/[0.065] flex flex-wrap items-center justify-between gap-2 bg-[#111318]">
    <!-- Breadcrumbs + Up Action -->
    <nav aria-label="Directory breadcrumbs" class="flex items-center gap-1 min-w-0 overflow-x-auto text-[12px]">
      {#if dfStore.breadcrumbs.length > 1}
        <button
          type="button"
          onclick={stepUp}
          aria-label="Go up one directory"
          title="Up one level"
          class="p-1 mr-1 rounded hover:bg-white/[0.08] text-[#a1aab8] hover:text-[#f1f5f9] shrink-0 transition-colors"
        >
          <ArrowUpLeft size={13} aria-hidden="true" />
        </button>
      {/if}
      {#each dfStore.breadcrumbs as bc, idx (bc.path)}
        {#if idx > 0}
          <ChevronRight size={13} aria-hidden="true" class="text-[#7c8798] shrink-0" />
        {/if}
        <button
          type="button"
          onclick={() => dfStore.drillInto(bc)}
          aria-current={idx === dfStore.breadcrumbs.length - 1 ? 'location' : undefined}
          class="px-1.5 py-0.5 rounded hover:bg-white/[0.06] truncate max-w-[160px] transition-colors
            {idx === dfStore.breadcrumbs.length - 1 ? 'text-[#34d399] font-medium' : 'text-[#a1aab8]'}"
        >
          {bc.name}
        </button>
      {/each}
    </nav>

    <!-- Controls: Color Encoding + Chart Mode -->
    <div class="flex items-center gap-2 shrink-0">
      <div role="group" aria-label="Color encoding" class="inline-flex rounded-md bg-[#090b0e] p-0.5 border border-white/[0.08]">
        <button
          type="button"
          onclick={() => (dfStore.colorMode = 'tier')}
          class="px-2 py-0.5 text-[11px] rounded transition-colors {dfStore.colorMode === 'tier' ? 'bg-[#1b1f27] text-[#f1f5f9] font-medium' : 'text-[#7c8798] hover:text-[#a1aab8]'}"
        >
          Safety Tier
        </button>
        <button
          type="button"
          onclick={() => (dfStore.colorMode = 'category')}
          class="px-2 py-0.5 text-[11px] rounded transition-colors {dfStore.colorMode === 'category' ? 'bg-[#1b1f27] text-[#f1f5f9] font-medium' : 'text-[#7c8798] hover:text-[#a1aab8]'}"
        >
          Category
        </button>
        <button
          type="button"
          onclick={() => (dfStore.colorMode = 'age')}
          class="px-2 py-0.5 text-[11px] rounded transition-colors {dfStore.colorMode === 'age' ? 'bg-[#1b1f27] text-[#f1f5f9] font-medium' : 'text-[#7c8798] hover:text-[#a1aab8]'}"
        >
          Age
        </button>
      </div>

      <div role="group" aria-label="Visualization type" class="inline-flex rounded-md bg-[#090b0e] p-0.5 border border-white/[0.08]">
        <button
          type="button"
          onclick={() => (dfStore.vizMode = 'sunburst')}
          class="flex items-center gap-1 px-2 py-0.5 text-[11px] rounded transition-colors
            {dfStore.vizMode === 'sunburst' ? 'bg-[#34d399]/15 text-[#34d399] font-medium' : 'text-[#7c8798] hover:text-[#a1aab8]'}"
        >
          <Disc size={12} aria-hidden="true" />
          <span>Sunburst</span>
        </button>
        <button
          type="button"
          onclick={() => (dfStore.vizMode = 'treemap')}
          class="flex items-center gap-1 px-2 py-0.5 text-[11px] rounded transition-colors
            {dfStore.vizMode === 'treemap' ? 'bg-[#34d399]/15 text-[#34d399] font-medium' : 'text-[#7c8798] hover:text-[#a1aab8]'}"
        >
          <LayoutGrid size={12} aria-hidden="true" />
          <span>Treemap</span>
        </button>
      </div>
    </div>
  </div>

  <!-- Spatial Canvas + Accessible Top Consumers Rail -->
  <div class="flex h-[276px] min-h-[240px]">
    <div bind:this={containerEl} class="relative flex-1 min-w-0 bg-[#0d0f12]">
      {#if dfStore.scanTree}
        <canvas
          bind:this={canvasEl}
          onmousemove={handlePointerMove}
          onmouseleave={() => { hoveredNode = null; render(); }}
          onclick={handleClick}
          class="w-full h-full block cursor-pointer"
        ></canvas>
      {:else}
        <div class="h-full p-5 flex items-center justify-center">
          <div class="flex flex-col items-center gap-3 text-center">
            <div class="w-10 h-10 rounded-full border-2 border-[#34d399]/25 border-t-[#34d399] animate-spin"></div>
            <div class="text-[12.5px] text-[#a1aab8]">Scanning APFS catalog via Darwin getattrlistbulk…</div>
          </div>
        </div>
      {/if}

      {#if hoveredNode}
        <div class="pointer-events-none absolute bottom-2.5 left-3 px-2.5 py-1.5 rounded-lg bg-[#15181e]/95 border border-white/[0.14] flex items-center gap-2 text-[11.5px] shadow-lg">
          <span class="font-medium text-[#f1f5f9] max-w-[180px] truncate">{hoveredNode.name}</span>
          <span class="mono text-[#34d399] font-medium">{formatBytes(hoveredNode.physicalBytes, dfStore.unitMode)}</span>
          <span
            class="mono text-[10px] px-1.5 py-0.5 rounded"
            style="color: {tierMeta(hoveredNode.riskTier).color}; background: {tierMeta(hoveredNode.riskTier).bg};"
          >
            {tierMeta(hoveredNode.riskTier).label}
          </span>
        </div>
      {/if}
    </div>

    <!-- Top Consumers & Legend Rail (Accessible list companion to canvas) -->
    <div class="hidden xl:flex w-[236px] shrink-0 border-l border-white/[0.065] bg-[#111318]/75 flex-col">
      <div class="px-3 py-2 border-b border-white/[0.055] text-[11px] font-medium text-[#a1aab8] flex items-center justify-between">
        <span>Top Consumers</span>
        <span class="mono text-[10.5px] text-[#7c8798]">
          {dfStore.scanTree ? formatBytes(dfStore.scanTree.physicalBytes, dfStore.unitMode) : '—'}
        </span>
      </div>
      <div class="flex-1 overflow-y-auto p-1.5 space-y-0.5">
        {#each topChildren as child (child.id)}
          {@const pct = dfStore.scanTree?.physicalBytes ? (child.physicalBytes / dfStore.scanTree.physicalBytes) * 100 : 0}
          <button
            type="button"
            onmouseenter={() => { hoveredNode = child; render(); }}
            onmouseleave={() => { hoveredNode = null; render(); }}
            onclick={() => { dfStore.selectNode(child); if (child.isDir) dfStore.drillInto(child); }}
            class="w-full px-2 py-1.5 rounded-md flex items-center gap-2 text-left hover:bg-white/[0.05] transition-colors"
          >
            <span
              class="w-2 h-2 rounded-full shrink-0"
              style="background: {baseColor(child)};"
              aria-hidden="true"
            ></span>
            <span class="text-[12px] text-[#f1f5f9] truncate flex-1">{child.name}</span>
            <span class="mono text-[11px] text-[#a1aab8] shrink-0">{pct >= 1 ? `${pct.toFixed(0)}%` : '<1%'}</span>
          </button>
        {/each}
      </div>
    </div>
  </div>
</section>
