<script lang="ts">
  import {
    Activity,
    Bot,
    Box,
    CopyCheck,
    Disc,
    FolderSearch,
    HardDrive,
    ShieldAlert,
    ShieldCheck,
  } from '@lucide/svelte';
  import { dfStore } from '../state.svelte';
  import { api } from '../api';
  import type { NavTab } from '../types';
  import BrandMark from './BrandMark.svelte';

  const navItems: { id: NavTab; label: string; icon: typeof Disc }[] = [
    { id: 'spatial', label: 'Spatial Map', icon: Disc },
    { id: 'system', label: 'System Data', icon: HardDrive },
    { id: 'devtools', label: 'Dev & Containers', icon: Box },
    { id: 'ai', label: 'Local AI & Agents', icon: Bot },
    { id: 'duplicates', label: 'Duplicates & Apps', icon: CopyCheck },
    { id: 'velocity', label: 'Velocity & Health', icon: Activity },
  ];

  function selectTab(id: NavTab) {
    dfStore.activeTab = id;
    if (id === 'system' && dfStore.systemCategories.length === 0) {
      dfStore.loadSystemData();
    } else if (id === 'devtools' && dfStore.devCandidates.length === 0) {
      dfStore.loadDevToolchains();
    } else if (id === 'ai' && dfStore.aiModels.length === 0) {
      dfStore.loadAIModels();
    } else if (id === 'duplicates') {
      if (dfStore.duplicatesSubTab === 'clutter' && dfStore.clutterCandidates.length === 0) {
        dfStore.loadClutterCandidates();
      } else if (dfStore.duplicatesSubTab === 'duplicates' && dfStore.duplicates.length === 0) {
        dfStore.loadDuplicates();
      } else if (dfStore.duplicatesSubTab === 'apps' && dfStore.appLeftovers.length === 0) {
        dfStore.loadAppLeftovers();
      }
    } else if (id === 'velocity') {
      dfStore.loadGrowthAndHealth();
    }
  }

  function setUnits(mode: 'gb' | 'gib') {
    dfStore.unitMode = mode;
    dfStore.updateTrayBadge();
  }
</script>

<aside class="w-[220px] shrink-0 bg-[#111318] border-r border-white/[0.075] flex flex-col select-none">
  <!-- Unified 52px macOS Titlebar Clearance + Brand Identity -->
  <div class="h-[52px] shrink-0 titlebar-drag flex items-center pl-[78px] pr-3 border-b border-white/[0.075]">
    <div class="flex items-center gap-2 titlebar-no-drag">
      <BrandMark size={18} class="text-[#a1aab8] shrink-0" />
      <span class="text-[13.5px] font-semibold tracking-[-0.01em] text-[#f1f5f9]">DiskForge</span>
    </div>
  </div>

  <!-- Primary Navigation -->
  <nav aria-label="Primary telemetry views" class="flex-1 px-2.5 py-3 space-y-0.5 overflow-y-auto">
    {#each navItems as item (item.id)}
      {@const active = dfStore.activeTab === item.id}
      {@const Icon = item.icon}
      <button
        type="button"
        onclick={() => selectTab(item.id)}
        aria-current={active ? 'page' : undefined}
        class="w-full relative flex items-center gap-2.5 px-2.5 py-2 rounded-lg text-left transition-colors
          {active
            ? 'bg-[#1b1f27] text-[#f1f5f9] shadow-[inset_0_1px_0_rgba(255,255,255,0.06)]'
            : 'text-[#a1aab8] hover:text-[#f1f5f9] hover:bg-white/[0.04]'}"
      >
        {#if active}
          <span class="absolute left-0 top-2 bottom-2 w-[2.5px] rounded-r bg-[#34d399]" aria-hidden="true"></span>
        {/if}
        <Icon size={15} aria-hidden="true" class={active ? 'text-[#34d399]' : 'text-[#7c8798]'} />
        <span class="text-[13px] font-medium truncate">{item.label}</span>
        {#if item.id === 'duplicates' && dfStore.latestTrashEvent}
          <span
            class="ml-auto w-2 h-2 rounded-full bg-[#60a5fa] shrink-0"
            title="Recent trashed app leftovers detected"
          ></span>
        {/if}
      </button>
    {/each}
  </nav>

  <!-- Quick Scan Trigger -->
  <div class="px-3 pb-3">
    <button
      type="button"
      onclick={() => dfStore.startScan(dfStore.scanRoot)}
      disabled={dfStore.scanning}
      aria-busy={dfStore.scanning}
      class="w-full flex items-center justify-center gap-2 py-2 px-3 rounded-lg text-[12.5px] font-medium transition-colors
        bg-[#1b1f27] text-[#f1f5f9] border border-white/[0.11] hover:bg-[#222732] hover:border-white/[0.18]"
    >
      <FolderSearch size={14} aria-hidden="true" class={dfStore.scanning ? 'text-[#34d399] animate-pulse' : 'text-[#34d399]'} />
      <span>{dfStore.scanning ? 'Scanning APFS…' : 'Rescan Storage'}</span>
    </button>
  </div>

  <!-- Hardware & Unit Controls Footer -->
  <div class="px-3 py-3 border-t border-white/[0.065] bg-[#0d0f12]/70 space-y-2.5">
    <div class="flex items-center justify-between">
      <span class="text-[11px] font-medium text-[#a1aab8]">Display Units</span>
      <div
        role="radiogroup"
        aria-label="Storage display units"
        class="inline-flex rounded-md bg-[#090b0e] p-0.5 border border-white/[0.08]"
      >
        <button
          type="button"
          role="radio"
          aria-checked={dfStore.unitMode === 'gb'}
          onclick={() => setUnits('gb')}
          class="mono px-2 py-0.5 text-[11px] rounded transition-colors
            {dfStore.unitMode === 'gb' ? 'bg-[#222732] text-[#f1f5f9] font-medium' : 'text-[#7c8798] hover:text-[#a1aab8]'}"
        >
          GB
        </button>
        <button
          type="button"
          role="radio"
          aria-checked={dfStore.unitMode === 'gib'}
          onclick={() => setUnits('gib')}
          class="mono px-2 py-0.5 text-[11px] rounded transition-colors
            {dfStore.unitMode === 'gib' ? 'bg-[#222732] text-[#f1f5f9] font-medium' : 'text-[#7c8798] hover:text-[#a1aab8]'}"
        >
          GiB
        </button>
      </div>
    </div>

    <div class="flex items-center justify-between text-[11.5px]">
      <div class="flex items-center gap-1.5">
        {#if dfStore.fdaStatus?.granted}
          <ShieldCheck size={13} aria-hidden="true" class="text-[#34d399]" />
          <span class="text-[#a1aab8]">Full Disk Access</span>
        {:else}
          <ShieldAlert size={13} aria-hidden="true" class="text-[#fbbf24]" />
          <span class="text-[#a1aab8]">Limited Access</span>
        {/if}
      </div>
      {#if dfStore.fdaStatus?.granted}
        <span class="mono text-[10.5px] font-medium text-[#34d399]">Active</span>
      {:else}
        <button
          type="button"
          onclick={() => api.openFdaSettings()}
          class="mono text-[10.5px] font-medium text-[#fbbf24] hover:underline"
        >
          Grant →
        </button>
      {/if}
    </div>

    <div class="flex items-center justify-between text-[10.5px] text-[#7c8798] pt-1.5 border-t border-white/[0.05]">
      <span class="inline-flex items-center gap-1.5">
        <span class="w-1.5 h-1.5 rounded-full bg-[#34d399]" aria-hidden="true"></span>
        Local-only · iCloud-safe
      </span>
    </div>
  </div>
</aside>
