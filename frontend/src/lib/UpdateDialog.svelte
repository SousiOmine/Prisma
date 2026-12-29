<script lang="ts">
  import type { UpdateStatus } from '../../bindings/github.com/SousiOmine/Prisma/models';
  import Modal from './Modal.svelte';
  import { updatePercent, updateSummary, updateWaitingLabel } from './updateText';

  interface Props {
    update: UpdateStatus;
    busy?: boolean;
    onRestart: () => void;
    onRetry: () => void;
    onClose: () => void;
  }

  let { update, busy = false, onRestart, onRetry, onClose }: Props = $props();

  const percent = $derived(updatePercent(update.progress));
  const summary = $derived(updateSummary(update.state, update));
  const waitingLabel = $derived(updateWaitingLabel(update.state, percent, '処理中…'));
</script>

<Modal
  {busy}
  onClose={onClose}
  labelledby="update-title"
  describedby="update-summary"
  zIndex={80}
  width="min(460px, 100%)"
  maxHeight="calc(100vh - 48px - var(--safe-top) - var(--safe-bottom))"
  overflowY="auto"
>
  <h2 id="update-title" class="dlg-title">アップデート</h2>
  <p id="update-summary" class="dlg-text summary" class:error={update.state === 'error'}>{summary}</p>

  {#if update.state === 'downloading'}
    <div class="progress" role="progressbar" aria-valuemin={0} aria-valuemax={100} aria-valuenow={percent} aria-label="ダウンロードの進捗">
      <span class="track"><span class="fill" style="width:{percent}%"></span></span>
      <span class="percent">{percent}%</span>
    </div>
  {/if}

  {#if update.notes}
    <section class="notes" aria-label="更新内容">
      <h3>更新内容</h3>
      <p>{update.notes}</p>
    </section>
  {/if}

  <p class="meta">
    現在のバージョン {update.currentVersion}{#if update.version} → {update.version}{/if}
  </p>

  <div class="dialog-actions">
    {#if update.state === 'ready'}
      <button class="btn btn-ghost" onclick={onClose} disabled={busy}>後で</button>
      <button class="btn btn-primary" onclick={onRestart} disabled={busy}>{busy ? '再起動しています…' : '再起動して更新'}</button>
    {:else if update.state === 'error'}
      <button class="btn btn-ghost" onclick={onClose} disabled={busy}>後で</button>
      <button class="btn btn-primary" onclick={onRetry} disabled={busy}>再試行</button>
    {:else if update.state === 'up-to-date' || update.state === 'idle'}
      <button class="btn btn-primary" onclick={onClose}>閉じる</button>
    {:else}
      <button class="btn btn-ghost" onclick={onClose}>後で</button>
      <button class="btn btn-primary" disabled>{waitingLabel}</button>
    {/if}
  </div>
</Modal>

<style>
  .summary.error {
    color: var(--danger-ink);
  }

  .progress {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 0 0 16px;
  }

  .track {
    flex: 1;
    height: 4px;
    border-radius: var(--radius-pill);
    background: var(--bg-field);
    overflow: hidden;
  }

  .fill {
    display: block;
    height: 100%;
    border-radius: var(--radius-pill);
    background: var(--text-secondary);
    transition: width 0.2s ease;
  }

  .percent {
    min-width: 40px;
    font-size: var(--fs-xs);
    font-variant-numeric: tabular-nums;
    color: var(--text-secondary);
    text-align: right;
  }

  .notes {
    margin: 0 0 16px;
  }

  .notes h3 {
    margin: 0 0 8px;
    font-size: var(--fs-xs);
    font-weight: 600;
    letter-spacing: 0.02em;
    color: var(--text-tertiary);
  }

  .notes p {
    margin: 0;
    max-height: 34vh;
    overflow-y: auto;
    padding: 12px 16px;
    border: 1px solid var(--border);
    border-radius: var(--radius-md);
    background: var(--bg-plain);
    font-size: var(--fs-sm);
    line-height: 1.7;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }

  .meta {
    margin: 0 0 16px;
    font-size: var(--fs-xs);
    color: var(--text-tertiary);
  }
</style>
