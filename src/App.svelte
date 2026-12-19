<script lang="ts">
  import { listen } from '@tauri-apps/api/event';
  import { onMount } from 'svelte';
  import { dfStore } from './lib/state.svelte';
  import type { TrashEvent } from './lib/types';
  import SidebarRail from './lib/components/SidebarRail.svelte';
  import StorageTruthHeader from './lib/components/StorageTruthHeader.svelte';
  import DiskVisualizer from './lib/components/DiskVisualizer.svelte';
  import VirtualFileTable from './lib/components/VirtualFileTable.svelte';
  import InspectorDrawer from './lib/components/InspectorDrawer.svelte';
  import SystemDataView from './lib/components/SystemDataView.svelte';
  import DevContainersView from './lib/components/DevContainersView.svelte';
  import LocalAiView from './lib/components/LocalAiView.svelte';
  import DuplicatesAppsView from './lib/components/DuplicatesAppsView.svelte';
  import VelocityHealthView from './lib/components/VelocityHealthView.svelte';
  import StagingManifestModal from './lib/components/StagingManifestModal.svelte';
  import CommandPaletteModal from './lib/components/CommandPaletteModal.svelte';

  onMount(() => {
    dfStore.init();

    const onKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        dfStore.commandPaletteOpen = !dfStore.commandPaletteOpen;
      }
    };
    window.addEventListener('keydown', onKeyDown);

    const unlistenTrash = listen<TrashEvent>('diskforge://trash-event', (event) => {
      dfStore.latestTrashEvent = event.payload;
      dfStore.showToast(`${event.payload.appName}.app trashed — review leftovers in Duplicates & Apps.`);
    });

    return () => {
      window.removeEventListener('keydown', onKeyDown);
      unlistenTrash.then((fn) => fn());
    };
  });
</script>

<div class="h-screen w-screen flex bg-[#0d0f12] text-[#f1f5f9] overflow-hidden">
  <SidebarRail />

  <main class="flex-1 min-w-0 flex flex-col overflow-hidden">
    <StorageTruthHeader />

    {#if dfStore.activeTab === 'spatial'}
      <div class="flex-1 min-h-0 flex overflow-hidden">
        <div class="flex-1 min-w-0 p-4 flex flex-col gap-3 overflow-hidden">
          <DiskVisualizer />
          <VirtualFileTable />
        </div>
        <InspectorDrawer />
      </div>
    {:else if dfStore.activeTab === 'system'}
      <SystemDataView />
    {:else if dfStore.activeTab === 'devtools'}
      <DevContainersView />
    {:else if dfStore.activeTab === 'ai'}
      <LocalAiView />
    {:else if dfStore.activeTab === 'duplicates'}
      <DuplicatesAppsView />
    {:else if dfStore.activeTab === 'velocity'}
      <VelocityHealthView />
    {/if}

    <StagingManifestModal />
    <CommandPaletteModal />
  </main>

  {#if dfStore.toastMessage}
    <div
      role="status"
      aria-live="polite"
      class="fixed bottom-16 right-5 z-50 px-3.5 py-2.5 rounded-lg bg-[#1b1f27] border border-[#34d399]/35 text-[12.5px] text-[#f1f5f9] shadow-2xl"
    >
      {dfStore.toastMessage}
    </div>
  {/if}
</div>
