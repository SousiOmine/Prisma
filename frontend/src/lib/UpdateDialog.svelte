<script lang="ts">
  import type { UpdateStatus } from '../../bindings/github.com/SousiOmine/Prisma/models';

  interface Props {
    update: UpdateStatus;
    busy?: boolean;
    onRestart: () => void;
    onRetry: () => void;
    onClose: () => void;
  }

  let { update, busy = false, onRestart, onRetry, onClose }: Props = $props();

  const percent = $derived(Math.max(0, Math.min(100, Math.round(update.progress ?? 0))));

  const summary = $derived.by(() => {
    switch (update.state) {
      case 'checking':
        return '最新のバージョンを確認しています…';
      case 'available':
        return `バージョン ${update.version} があります。ダウンロードを開始しています。`;
      case 'downloading':
        return `バージョン ${update.version} をダウンロードしています。`;
      case 'verifying':
        return 'ダウンロードした更新を検証しています…';
      case 'installing':
        return '更新を適用しています…';
      case 'ready':
        return `バージョン ${update.version} の準備ができました。再起動すると更新が反映されます。`;
      case 'up-to-date':
        return 'お使いの Prisma は最新です。';
      case 'error':
        return update.error || '更新を準備できませんでした。';
      default:
        return '更新を確認できます。';
    }
  });

  const waitingLabel = $derived.by(() => {
    switch (update.state) {
      case 'checking':
        return '確認中…';
      case 'available':
      case 'downloading':
        return `ダウンロード中 ${percent}%`;
      case 'verifying':
        return '検証中…';
      case 'installing':
        return '適用中…';
      default:
        return '処理中…';
    }
  });

  function onKeydown(e: KeyboardEvent) {
    if (e.key === 'Escape' && !busy) {
      e.preventDefault();
      onClose();
    }
  }
</script>

<svelte:window onkeydown={onKeydown} />

<div
  class="overlay"
  role="presentation"
  onclick={(e) => {
    if (e.target === e.currentTarget && !busy) onClose();
  }}
>
  <div class="dialog" role="dialog" aria-modal="true" aria-labelledby="update-title" aria-describedby="update-summary">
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
  </div>
</div>

<style>
  .overlay {
    animation: overlay-in 0.16s ease-out;
    position: fixed;
    inset: 0;
    z-index: 80;
    display: grid;
    place-items: center;
    padding: 24px;
    background: var(--overlay);
  }

  .dialog {
    animation: dialog-in 0.22s var(--ease-out);
    width: min(460px, 100%);
    max-height: calc(100vh - 48px);
    overflow-y: auto;
    padding: 22px 22px 18px;
    border-radius: 18px;
    background: var(--bg);
    box-shadow: var(--shadow-md);
  }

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
