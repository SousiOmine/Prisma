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
  maxHeight="calc(100vh - 48px)"
  overflowY="auto"
>
  <h2 id="update-title">アップデート</h2>
  <p id="update-summary" class="summary" class:error={update.state === 'error'}>{summary}</p>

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

  <div class="actions">
    {#if update.state === 'ready'}
      <button class="ghost" onclick={onClose} disabled={busy}>後で</button>
      <button class="primary" onclick={onRestart} disabled={busy}>{busy ? '再起動しています…' : '再起動して更新'}</button>
    {:else if update.state === 'error'}
      <button class="ghost" onclick={onClose} disabled={busy}>後で</button>
      <button class="primary" onclick={onRetry} disabled={busy}>再試行</button>
    {:else if update.state === 'up-to-date' || update.state === 'idle'}
      <button class="primary" onclick={onClose}>閉じる</button>
    {:else}
      <button class="ghost" onclick={onClose}>後で</button>
      <button class="primary" disabled>{waitingLabel}</button>
    {/if}
  </div>
</Modal>

<style>
  h2 {
    margin: 0 0 8px;
    font-size: 16px;
    font-weight: 700;
  }

  .summary {
    margin: 0 0 14px;
    font-size: 13px;
    line-height: 1.7;
    color: var(--text-secondary);
  }

  .summary.error {
    color: var(--accent-ink);
  }

  .progress {
    display: flex;
    align-items: center;
    gap: 10px;
    margin: 0 0 14px;
  }

  .track {
    flex: 1;
    height: 4px;
    border-radius: 999px;
    background: var(--bg-field);
    overflow: hidden;
  }

  .fill {
    display: block;
    height: 100%;
    border-radius: 999px;
    background: var(--text-secondary);
    transition: width 0.2s ease;
  }

  .percent {
    min-width: 34px;
    font-size: 11.5px;
    font-variant-numeric: tabular-nums;
    color: var(--text-secondary);
    text-align: right;
  }

  .notes {
    margin: 0 0 14px;
  }

  .notes h3 {
    margin: 0 0 6px;
    font-size: 11.5px;
    font-weight: 600;
    letter-spacing: 0.02em;
    color: var(--text-tertiary);
  }

  .notes p {
    margin: 0;
    max-height: 34vh;
    overflow-y: auto;
    padding: 11px 13px;
    border: 1px solid var(--border);
    border-radius: var(--radius-md);
    background: var(--bg-plain);
    font-size: 13px;
    line-height: 1.75;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }

  .meta {
    margin: 0 0 16px;
    font-size: 11.5px;
    color: var(--text-tertiary);
  }

  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
  }

  button {
    height: 34px;
    padding: 0 14px;
    border-radius: 9px;
    font-size: 13px;
    font-weight: 600;
  }

  .ghost {
    color: var(--text-secondary);
  }

  .ghost:hover:not(:disabled) {
    background: var(--bg-hover);
    color: var(--text);
  }

  .primary {
    background: var(--accent);
    color: var(--on-accent);
  }

  .primary:hover:not(:disabled) {
    background: var(--accent-hover);
  }

  button:disabled {
    opacity: 0.55;
  }
</style>
