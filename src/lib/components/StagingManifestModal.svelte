<script lang="ts">
  import { AlertTriangle, CheckCircle2, ShieldAlert, Terminal, Trash2, X } from '@lucide/svelte';
  import { dfStore } from '../state.svelte';
  import { api } from '../api';
  import { formatBytes, tierMeta } from '../format';

  let confirmDanger = $state(false);
  let closeBtnEl: HTMLButtonElement | undefined = $state();
  let unit = $derived(dfStore.unitMode);

  function closeModal() {
    if (dfStore.executingCleanup) return;
    dfStore.manifestModalOpen = false;
    confirmDanger = false;
  }

  function handleWindowKeydown(e: KeyboardEvent) {
    if (e.key === 'Escape' && dfStore.manifestModalOpen) {
      e.preventDefault();
      closeModal();
    }
  }

  async function quitAndRebuildManifest(proc: string) {
    await api.quitAppProcess(proc);
    setTimeout(() => {
      dfStore.openPreviewManifest();
    }, 1000);
  }

  $effect(() => {
    if (dfStore.manifestModalOpen && closeBtnEl) {
      closeBtnEl.focus();
    }
  });
</script>

<svelte:window onkeydown={handleWindowKeydown} />

<!-- Persistent Bottom Staging Bar -->
{#if dfStore.stagedList.length > 0 && !dfStore.manifestModalOpen}
  <div class="border-t border-[#34d399]/30 bg-[#111318] px-5 py-2.5 flex items-center justify-between gap-4 shrink-0">
    <div class="flex items-center gap-3">
      <div class="w-2 h-2 rounded-full bg-[#34d399]" aria-hidden="true"></div>
      <div class="text-[12.5px] text-[#f1f5f9]">
        <strong>{dfStore.stagedList.length}</strong> item{dfStore.stagedList.length === 1 ? '' : 's'} staged · True Reclaimable:
        <span class="mono font-semibold text-[#34d399]">{formatBytes(dfStore.stagedBytes, unit)}</span>
      </div>
    </div>
    <div class="flex items-center gap-2">
      <button
        type="button"
        onclick={() => dfStore.clearStaged()}
        class="px-3 py-1.5 rounded-lg text-[12px] font-medium text-[#a1aab8] hover:text-[#f1f5f9] bg-white/[0.04] border border-white/[0.08] transition-colors"
      >
        Clear Queue
      </button>
      <button
        type="button"
        onclick={() => dfStore.openPreviewManifest()}
        class="flex items-center gap-1.5 px-3.5 py-1.5 rounded-lg text-[12px] font-semibold transition-colors
          bg-[#34d399] text-[#090b0e] hover:bg-[#4adeaa]"
      >
        <Terminal size={13} aria-hidden="true" />
        <span>Preview Manifest & Execute</span>
      </button>
    </div>
  </div>
{/if}

<!-- Pre-Flight Preview Manifest Modal -->
{#if dfStore.manifestModalOpen && dfStore.activeManifest}
  {@const mf = dfStore.activeManifest}
  <div
    class="fixed inset-0 z-50 bg-black/75 backdrop-blur-sm flex items-center justify-center p-5"
    role="presentation"
    onclick={(e) => { if (e.target === e.currentTarget) closeModal(); }}
  >
    <div
      role="dialog"
      aria-modal="true"
      aria-labelledby="manifest-modal-title"
      class="w-full max-w-[740px] max-h-[85vh] bg-[#15181e] border border-white/[0.14] rounded-xl shadow-2xl flex flex-col overflow-hidden"
    >
      <div class="px-5 py-3.5 border-b border-white/[0.075] bg-[#111318] flex items-center justify-between">
        <div>
          <h3 id="manifest-modal-title" class="text-[14.5px] font-semibold text-[#f1f5f9] m-0">Pre-Flight Cleanup Manifest</h3>
          <p class="text-[12px] text-[#a1aab8] m-0 mt-0.5">
            Trash-first execution preserves Finder "Put Back". CLI actions run strictly via audited commands below.
          </p>
        </div>
        <button
          bind:this={closeBtnEl}
          type="button"
          onclick={closeModal}
          aria-label="Close manifest dialog"
          class="p-1.5 rounded-lg hover:bg-white/[0.08] text-[#a1aab8] hover:text-[#f1f5f9] transition-colors"
        >
          <X size={16} aria-hidden="true" />
        </button>
      </div>

      <div class="p-5 overflow-y-auto space-y-3 flex-1">
        {#if dfStore.lastExecutionResult}
          {@const res = dfStore.lastExecutionResult}
          {@const allFailed = res.failed > 0 && res.succeeded === 0}
          {@const partial = res.failed > 0 && res.succeeded > 0}
          <div
            role="status"
            aria-live="polite"
            class="panel p-4 space-y-1.5 {allFailed
              ? 'border-[#f87171]/40 bg-[#f87171]/10'
              : partial
                ? 'border-[#fbbf24]/40 bg-[#fbbf24]/10'
                : 'border-[#34d399]/40 bg-[#34d399]/10'}"
          >
            <div
              class="flex items-center gap-2 font-semibold text-[13px] {allFailed
                ? 'text-[#fecaca]'
                : partial
                  ? 'text-[#fde68a]'
                  : 'text-[#34d399]'}"
            >
              {#if res.failed > 0}
                <AlertTriangle size={16} aria-hidden="true" />
              {:else}
                <CheckCircle2 size={16} aria-hidden="true" />
              {/if}
              <span>Cleanup Complete: {res.succeeded} succeeded, {res.failed} failed</span>
            </div>
            <div class="mono text-[12px] text-[#f1f5f9]">
              Physically Free: {formatBytes(res.preFreeBytes, unit)} → {formatBytes(res.postFreeBytes, unit)}
              (Δ {res.reclaimedBytes >= 0 ? '+' : '-'}{formatBytes(Math.abs(res.reclaimedBytes), unit)})
            </div>
            {#if (res.errors?.length ?? 0) > 0}
              <div class="text-[11.5px] text-[#fecaca] space-y-0.5 pt-1">
                {#each res.errors ?? [] as err}
                  <div>• {err}</div>
                {/each}
              </div>
            {/if}
          </div>
        {/if}

        {#each mf.items as item (item.id)}
          {@const tm = tierMeta(item.riskTier)}
          <div class="panel-well p-3.5 space-y-1.5">
            <div class="flex items-center justify-between gap-2">
              <div class="flex items-center gap-2 min-w-0">
                <span class="font-semibold text-[#f1f5f9] text-[13px] truncate">{item.title}</span>
                <span
                  class="mono text-[10px] font-medium px-1.5 py-0.5 rounded border shrink-0"
                  style="color: {tm.color}; background: {tm.bg}; border-color: {tm.border};"
                >
                  {tm.label}
                </span>
              </div>
              <span class="mono text-[12.5px] font-semibold text-[#34d399] shrink-0">
                {formatBytes(item.trueReclaimableBytes, unit)}
              </span>
            </div>

            {#if item.blockedByProcess}
              <div class="flex items-center justify-between gap-2 px-2.5 py-1.5 rounded-md bg-[#f87171]/12 border border-[#f87171]/35 text-[11.5px] text-[#fecaca]">
                <span class="flex items-center gap-1.5">
                  <ShieldAlert size={13} aria-hidden="true" />
                  Process Guard blocked while <strong>{item.blockedByProcess}</strong> is running.
                </span>
                <button
                  type="button"
                  onclick={() => quitAndRebuildManifest(item.blockedByProcess!)}
                  class="mono text-[10.5px] font-medium px-2 py-0.5 rounded bg-[#f87171]/25 hover:bg-[#f87171]/35 transition-colors"
                >
                  Quit App & Recheck
                </button>
              </div>
            {/if}

            {#each item.commands ?? [] as cmd}
              <div class="mono text-[11px] text-[#60a5fa] bg-[#06080a] px-2.5 py-1.5 rounded border border-white/[0.06] overflow-x-auto">
                $ {cmd}
              </div>
            {/each}
            <div class="text-[11.5px] text-[#a1aab8]">{item.rebuildNote}</div>
          </div>
        {/each}

        {#if mf.hasDangerItems}
          <label class="flex items-start gap-2.5 p-3 rounded-lg bg-[#f87171]/10 border border-[#f87171]/35 cursor-pointer text-[12px] text-[#fecaca]">
            <input type="checkbox" bind:checked={confirmDanger} class="mt-0.5 accent-[#f87171]" />
            <span>
              <AlertTriangle size={13} aria-hidden="true" class="inline mr-1" />
              <strong>Danger-Tier Confirmation:</strong> This manifest contains non-regenerable data (e.g. Xcode Archives, iOS Backups, or AVDs). I have verified backups.
            </span>
          </label>
        {/if}
      </div>

      <div class="px-5 py-3.5 border-t border-white/[0.075] bg-[#111318] flex items-center justify-between">
        <div class="mono text-[12px] text-[#a1aab8]">
          Total Estimated Recovery: <strong class="text-[#34d399]">{formatBytes(mf.totalReclaimable, unit)}</strong>
        </div>
        <div class="flex items-center gap-2">
          <button
            type="button"
            onclick={closeModal}
            class="px-3 py-1.5 rounded-lg text-[12px] font-medium text-[#a1aab8] hover:text-[#f1f5f9] bg-white/[0.04] border border-white/[0.08] transition-colors"
          >
            Close
          </button>
          {#if !dfStore.lastExecutionResult}
            <button
              type="button"
              onclick={() => dfStore.executeManifest(confirmDanger)}
              disabled={dfStore.executingCleanup || (mf.hasDangerItems && !confirmDanger)}
              class="flex items-center gap-1.5 px-4 py-1.5 rounded-lg text-[12px] font-semibold transition-colors
                bg-[#34d399] text-[#090b0e] hover:bg-[#4adeaa]"
            >
              {#if dfStore.executingCleanup}
                <span>Executing…</span>
              {:else}
                <Trash2 size={13} aria-hidden="true" />
                <span>Execute Manifest</span>
              {/if}
            </button>
          {/if}
        </div>
      </div>
    </div>
  </div>
{/if}
