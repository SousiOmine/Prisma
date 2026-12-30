<script module lang="ts">
  export type AndroidCheckState = 'idle' | 'checking' | 'up-to-date' | 'available' | 'error';
</script>

<script lang="ts">
  import type { UpdateStatus } from '../../bindings/github.com/SousiOmine/Prisma/models';
  import {
    isUpdateDownloading,
    isUpdateWorking,
    updatePercent as clampPercent,
    updateStatusMessage,
    updateWaitingLabel,
  } from './updateText';

  interface Props {
    version: string;
    configDir: string;
    dataDir: string;
    canQuit: boolean;
    update: UpdateStatus | null;
    updatesSupported: boolean;
    android?: boolean;
    updateBusy: boolean;
    androidState: AndroidCheckState;
    androidVersion: string;
    androidError: string;
    androidOpening: boolean;
    onQuit: () => void;
    onCheckUpdate: () => void;
    onRestartUpdate: () => void;
    onCheckAndroidUpdate: () => void;
    onOpenDownloadPage: () => void;
  }

  let {
    version,
    configDir,
    dataDir,
    canQuit,
    update,
    updatesSupported,
    android = false,
    updateBusy,
    androidState,
    androidVersion,
    androidError,
    androidOpening,
    onQuit,
    onCheckUpdate,
    onRestartUpdate,
    onCheckAndroidUpdate,
    onOpenDownloadPage,
  }: Props = $props();

  const updateState = $derived(update?.state ?? 'idle');
  const updatePercent = $derived(clampPercent(update?.progress));
  const updateWorking = $derived(isUpdateWorking(updateState));
  const updateDownloading = $derived(isUpdateDownloading(updateState));
  const updateWorkingLabel = $derived(updateWaitingLabel(updateState, updatePercent));
  const updateMessage = $derived(updateStatusMessage(updateState, update ?? {}));

  function handleUpdateClick() {
    if (updateState === 'ready') onRestartUpdate();
    else onCheckUpdate();
  }

  const androidMessage = $derived.by(() => {
    switch (androidState) {
      case 'checking':
        return '最新のバージョンを確認しています…';
      case 'up-to-date':
        return '最新です。';
      case 'available':
        return androidVersion
          ? `バージョン ${androidVersion} が公開されています。ダウンロードページを開いて新しいバージョンのアプリをインストールしてください。`
          : '新しいバージョンが公開されています。ダウンロードページを開いて新しいバージョンのアプリをインストールしてください。';
      case 'error':
        return androidError || '更新を確認できませんでした。';
      default:
        return '';
    }
  });
</script>

<dl>
  <div class="info-row">
    <dt>バージョン</dt>
    <dd class="version-cell">
      <span class="version-number">{version || '不明'}</span>
      {#if updatesSupported}
        {#if updateWorking}
          <span class="update-working">{updateWorkingLabel}</span>
        {:else}
          <button
            class="update-button"
            class:primary={updateState === 'ready'}
            disabled={updateState === 'ready' && updateBusy}
            onclick={handleUpdateClick}
          >
            {#if updateState === 'ready'}
              {updateBusy ? '再起動しています…' : '再起動して更新'}
            {:else if updateState === 'error'}
              再試行
            {:else}
              アップデートを確認
            {/if}
          </button>
        {/if}
      {:else if android}
        {#if androidState === 'checking'}
          <span class="update-working">確認中…</span>
        {:else if androidState === 'available'}
          <button
            class="update-button primary"
            disabled={androidOpening}
            onclick={onOpenDownloadPage}
          >
            {androidOpening ? '開いています…' : 'ダウンロードページを開く'}
          </button>
        {:else}
          <button class="update-button" onclick={onCheckAndroidUpdate}>
            {androidState === 'error' ? '再試行' : 'アップデートを確認'}
          </button>
        {/if}
      {/if}
    </dd>
  </div>
  <div class="info-row">
    <dt>設定フォルダ</dt>
    <dd title={configDir}>{configDir}</dd>
  </div>
  <div class="info-row">
    <dt>データフォルダ</dt>
    <dd title={dataDir}>{dataDir}</dd>
  </div>
</dl>
{#if updatesSupported && updateMessage}
  <div class="update-status">
    <p class="update-message" class:error={updateState === 'error'} role="status" aria-live="polite">
      {updateMessage}
    </p>
    {#if updateDownloading}
      <div
        class="update-progress"
        role="progressbar"
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={updatePercent}
        aria-label="ダウンロードの進捗"
      >
        <span class="update-track"><span class="update-fill" style="width:{updatePercent}%"></span></span>
        <span class="update-percent">{updatePercent}%</span>
      </div>
    {/if}
  </div>
{/if}
{#if updatesSupported && updateState === 'ready' && update?.notes}
  <section class="update-notes" aria-label="更新内容">
    <h4>更新内容</h4>
    <p>{update.notes}</p>
  </section>
{/if}
{#if android && androidMessage}
  <div class="update-status">
    <p class="update-message" class:error={androidState === 'error'} role="status" aria-live="polite">
      {androidMessage}
    </p>
  </div>
{/if}
{#if canQuit}
  <div class="quit-row">
    <button class="quit-button" onclick={onQuit}>Prismaを終了</button>
    <span class="hint">ウィンドウを閉じてもバックグラウンドで動作します。</span>
  </div>
{/if}

<style>
  dl {
    margin: 0;
  }

  .info-row {
    display: flex;
    gap: 12px;
    align-items: baseline;
    padding: 8px 0;
    font-size: var(--fs-xs);
  }

  dt {
    flex-shrink: 0;
    width: 128px;
    color: var(--text-secondary);
    white-space: nowrap;
  }

  dd {
    flex: 1;
    min-width: 0;
    margin: 0;
    overflow: hidden;
    color: var(--text-tertiary);
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .version-cell {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: flex-start;
    gap: 8px 8px;
    overflow: visible;
    white-space: normal;
  }

  .version-cell .update-button {
    margin-left: auto;
    max-width: 100%;
  }

  .version-number {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .update-working {
    flex-shrink: 0;
    font-size: var(--fs-xs);
    font-variant-numeric: tabular-nums;
    color: var(--text-secondary);
    white-space: nowrap;
  }

  .update-button {
    flex-shrink: 0;
    height: 32px;
    padding: 0 8px;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--bg);
    color: var(--text);
    font-size: var(--fs-sm);
    font-weight: 500;
    white-space: nowrap;
    transition: background 0.12s ease, border-color 0.12s ease;
  }

  .update-button:hover:not(:disabled) {
    background: var(--bg-hover);
    border-color: var(--border-strong);
  }

  .update-button.primary {
    border-color: transparent;
    background: var(--confirm);
    color: var(--on-accent);
    font-weight: 600;
  }

  .update-button.primary:hover:not(:disabled) {
    background: var(--confirm-hover);
  }

  .update-button:disabled {
    opacity: 0.55;
  }

  .update-status {
    margin-top: 12px;
  }

  .update-message {
    margin: 0;
    font-size: var(--fs-xs);
    line-height: 1.65;
    color: var(--text-secondary);
  }

  .update-message.error {
    color: var(--danger-ink);
  }

  .update-progress {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-top: 8px;
  }

  .update-track {
    flex: 1;
    height: 4px;
    border-radius: var(--radius-pill);
    background: var(--bg-field);
    overflow: hidden;
  }

  .update-fill {
    display: block;
    height: 100%;
    border-radius: var(--radius-pill);
    background: var(--text-secondary);
    transition: width 0.2s ease;
  }

  .update-percent {
    min-width: 32px;
    font-size: var(--fs-xs);
    font-variant-numeric: tabular-nums;
    color: var(--text-secondary);
    text-align: right;
  }

  .update-notes {
    margin-top: 8px;
  }

  .update-notes h4 {
    margin: 0 0 8px;
    font-size: var(--fs-xs);
    font-weight: 600;
    letter-spacing: 0.02em;
    color: var(--text-tertiary);
  }

  .update-notes p {
    margin: 0;
    max-height: 128px;
    overflow-y: auto;
    padding: 8px 12px;
    border: 1px solid var(--border);
    border-radius: var(--radius-md);
    background: var(--bg-plain);
    font-size: var(--fs-sm);
    line-height: 1.7;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }

  .quit-row {
    display: flex;
    align-items: center;
    gap: 12px;
    margin-top: 24px;
    padding-top: 16px;
    border-top: 1px solid var(--border);
  }

  .quit-row .hint {
    margin: 0;
  }

  .hint {
    margin: 8px 0 0;
    font-size: var(--fs-xs);
    line-height: 1.65;
    color: var(--text-tertiary);
  }

  .quit-button {
    flex-shrink: 0;
    height: 32px;
    padding: 0 12px;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    font-size: var(--fs-sm);
    color: var(--text-secondary);
  }

  .quit-button:hover {
    background: var(--bg-hover);
    color: var(--text);
  }

  @media (pointer: coarse) {
    .info-row {
      gap: 8px;
      padding: 12px 0;
      font-size: var(--fs-sm);
    }

    .update-button,
    .quit-button {
      height: var(--tap);
    }
  }
</style>
