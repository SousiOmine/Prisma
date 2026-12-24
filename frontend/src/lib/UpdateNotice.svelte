<script lang="ts">
  import type { UpdateStatus } from '../../bindings/github.com/SousiOmine/Prisma/models';
  import { updatePercent } from './updateText';

  interface Props {
    update: UpdateStatus;
    onclick: () => void;
  }

  let { update, onclick }: Props = $props();

  const percent = $derived(updatePercent(update.progress));

  const title = $derived.by(() => {
    if (update.state === 'ready') return `バージョン ${update.version} の準備ができました`;
    if (update.state === 'error') return '更新を準備できませんでした';
    return `新しいバージョン ${update.version}`;
  });

  const detail = $derived.by(() => {
    switch (update.state) {
      case 'available':
        return 'ダウンロードを開始します';
      case 'downloading':
        return `ダウンロード中 ${percent}%`;
      case 'verifying':
      case 'installing':
        return '更新を準備しています…';
      case 'ready':
        return 'クリックして再起動';
      case 'error':
        return update.error || 'クリックして詳細を表示';
      default:
        return '';
    }
  });
</script>

<button class="update-card" class:ready={update.state === 'ready'} onclick={onclick}>
  <span class="update-title">{title}</span>
  <span class="update-detail">{detail}</span>
  {#if update.state === 'downloading'}
    <span class="update-track" aria-hidden="true">
      <span class="update-fill" style="width:{percent}%"></span>
    </span>
  {/if}
</button>

<style>
  .update-card {
    display: block;
    width: 100%;
    margin-bottom: 6px;
    padding: 9px 10px 10px;
    border: 1px solid var(--border);
    border-radius: var(--radius-md);
    background: var(--bg);
    text-align: left;
    transition: background 0.12s ease, border-color 0.12s ease;
  }

  .update-card:hover {
    background: var(--bg-hover);
    border-color: var(--border-strong);
  }

  .update-title {
    display: block;
    font-size: 12.5px;
    font-weight: 600;
    line-height: 1.45;
    color: var(--text);
  }

  .update-detail {
    display: block;
    margin-top: 1px;
    font-size: 11.5px;
    line-height: 1.45;
    color: var(--text-secondary);
  }

  .update-track {
    display: block;
    height: 3px;
    margin-top: 7px;
    border-radius: 999px;
    background: var(--bg-field);
    overflow: hidden;
  }

  .update-fill {
    display: block;
    height: 100%;
    border-radius: 999px;
    background: var(--text-secondary);
    transition: width 0.2s ease;
  }
</style>
