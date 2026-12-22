<script lang="ts">
  import { onMount } from 'svelte';
  import { ArrowLeft, Check, ChevronRight, Globe, Monitor, Moon, Palette, Power, Sun, X } from '@lucide/svelte';
  import { AppService } from '../../bindings/github.com/SousiOmine/Prisma';
  import type { WebClipSettings } from '../../bindings/github.com/SousiOmine/Prisma/internal/core/models';
  import type { AutostartStatus, UpdateStatus } from '../../bindings/github.com/SousiOmine/Prisma/models';
  import { ACCENT_CHOICES, type AppearanceValue } from './appearance';
  import { errorMessage } from './format';

  interface Props {
    appearance: AppearanceValue;
    configDir: string;
    dataDir: string;
    version: string;
    canQuit: boolean;
    update: UpdateStatus | null;
    updatesSupported: boolean;
    android?: boolean;
    updateBusy: boolean;
    onChange: (next: AppearanceValue) => void;
    onQuit: () => void;
    onCheckUpdate: () => void;
    onRestartUpdate: () => void;
    onClose: () => void;
  }

  let {
    appearance,
    configDir,
    dataDir,
    version,
    canQuit,
    update,
    updatesSupported,
    android = false,
    updateBusy,
    onChange,
    onQuit,
    onCheckUpdate,
    onRestartUpdate,
    onClose,
  }: Props = $props();

  type CategoryId = 'appearance' | 'webclip' | 'startup' | 'device';

  const categories: { id: CategoryId; label: string; icon: typeof Palette }[] = [
    { id: 'appearance', label: '外観', icon: Palette },
    { id: 'webclip', label: 'ウェブクリップ', icon: Globe },
    { id: 'startup', label: '起動', icon: Power },
    { id: 'device', label: 'この端末', icon: Monitor },
  ];

  let category = $state<CategoryId>('appearance');
  let compact = $state(false);
  let detailOpen = $state(false);
  let panelEl = $state<HTMLElement | null>(null);

  let webClip = $state<WebClipSettings | null>(null);
  let clipError = $state('');
  let clipSaving = $state(false);
  let clipClearing = $state(false);

  let autostart = $state<AutostartStatus | null>(null);
  let autostartBusy = $state(false);
  let autostartError = $state('');

  const visibleCategories = $derived(categories.filter((c) => c.id !== 'startup' || autostart?.supported === true));
  const activeCategory = $derived(visibleCategories.find((c) => c.id === category) ?? categories[0]);

  const clipKey = $derived.by(() => {
    if (!webClip || !webClip.storedLibraryId) return '';
    return webClip.storedLibraryId + '\n' + (webClip.storedNotebookId ?? '');
  });

  // 既定の「Webクリップ」は専用の選択肢にまとめ、同じ名前のノートブックを二重に並べない。
  const clipChoices = $derived.by(() => {
    if (!webClip) return [];
    const dest = webClip.destination;
    return (webClip.choices ?? []).filter(
      (c) =>
        !(
          dest &&
          dest.isDefault &&
          c.notebookId !== '' &&
          c.libraryId === dest.libraryId &&
          c.notebookId === dest.notebookId
        ),
    );
  });

  const multiLibrary = $derived.by(() => new Set(clipChoices.map((c) => c.libraryId)).size > 1);
  const pairedNames = $derived.by(() => (webClip?.clients ?? []).join('、'));

  const updateState = $derived(update?.state ?? 'idle');
  const updatePercent = $derived(Math.max(0, Math.min(100, Math.round(update?.progress ?? 0))));
  const updateWorking = $derived(
    updateState === 'checking' ||
      updateState === 'available' ||
      updateState === 'downloading' ||
      updateState === 'verifying' ||
      updateState === 'installing',
  );
  const updateDownloading = $derived(updateState === 'available' || updateState === 'downloading');

  const updateWorkingLabel = $derived.by(() => {
    switch (updateState) {
      case 'checking':
        return '確認中…';
      case 'available':
      case 'downloading':
        return `ダウンロード中 ${updatePercent}%`;
      case 'verifying':
        return '検証中…';
      case 'installing':
        return '適用中…';
      default:
        return '';
    }
  });

  const updateMessage = $derived.by(() => {
    switch (updateState) {
      case 'checking':
        return '最新のバージョンを確認しています…';
      case 'up-to-date':
        return '最新です。';
      case 'available':
      case 'downloading':
        return update?.version
          ? `バージョン ${update.version} をダウンロードしています。`
          : '更新をダウンロードしています。';
      case 'verifying':
        return 'ダウンロードした更新を検証しています…';
      case 'installing':
        return '更新を適用しています…';
      case 'ready':
        return update?.version
          ? `バージョン ${update.version} の準備ができました。再起動すると更新が反映されます。`
          : '更新の準備ができました。再起動すると更新が反映されます。';
      case 'error':
        return update?.error || '更新を確認できませんでした。';
      default:
        return '';
    }
  });

  function handleUpdateClick() {
    if (updateState === 'ready') onRestartUpdate();
    else onCheckUpdate();
  }

  type AndroidCheckState = 'idle' | 'checking' | 'up-to-date' | 'available' | 'error';
  let androidState = $state<AndroidCheckState>('idle');
  let androidVersion = $state('');
  let androidError = $state('');
  let androidOpening = $state(false);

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

  async function checkAndroidUpdate() {
    if (androidState === 'checking') return;
    androidState = 'checking';
    androidVersion = '';
    androidError = '';
    try {
      const res = await AppService.CheckAndroidUpdate();
      if (res?.available) {
        androidVersion = res.version ?? '';
        androidState = 'available';
      } else {
        androidState = 'up-to-date';
      }
    } catch (err) {
      androidError = errorMessage(err);
      androidState = 'error';
    }
  }

  async function openDownloadPage() {
    if (androidOpening) return;
    androidOpening = true;
    try {
      await AppService.OpenDownloadPage();
    } catch (err) {
      androidError = errorMessage(err);
      androidState = 'error';
    } finally {
      androidOpening = false;
    }
  }

  onMount(() => {
    void loadWebClip();
    void loadAutostart();
    const query = window.matchMedia('(max-width: 640px)');
    const sync = () => {
      compact = query.matches;
      if (!compact) detailOpen = false;
    };
    sync();
    query.addEventListener('change', sync);
    return () => query.removeEventListener('change', sync);
  });

  // 狭い画面でカテゴリの中身を開いているときだけ、1段戻る。
  export function back(): boolean {
    if (compact && detailOpen) {
      detailOpen = false;
      return true;
    }
    return false;
  }

  function selectCategory(id: CategoryId) {
    category = id;
    if (compact) detailOpen = true;
    if (panelEl) panelEl.scrollTop = 0;
  }

  async function loadAutostart() {
    try {
      autostart = await AppService.GetAutostart();
    } catch (err) {
      autostartError = errorMessage(err);
    }
  }

  async function toggleAutostart() {
    if (!autostart || autostartBusy || !autostart.supported) return;
    autostartBusy = true;
    autostartError = '';
    try {
      autostart = await AppService.SetAutostart(!autostart.enabled);
    } catch (err) {
      autostartError = errorMessage(err);
    } finally {
      autostartBusy = false;
    }
  }

  async function loadWebClip() {
    try {
      webClip = await AppService.GetWebClipSettings();
    } catch (err) {
      clipError = errorMessage(err);
    }
  }

  function choiceLabel(c: { libraryName: string; notebookId: string; notebookName: string; relPath: string }): string {
    const name = c.notebookId ? c.relPath : c.notebookName;
    return multiLibrary ? `${c.libraryName} / ${name}` : name;
  }

  async function changeDestination(raw: string) {
    if (!webClip || clipSaving) return;
    const sep = raw.indexOf('\n');
    const libraryID = sep >= 0 ? raw.slice(0, sep) : '';
    const notebookID = sep >= 0 ? raw.slice(sep + 1) : '';
    clipSaving = true;
    clipError = '';
    try {
      webClip = await AppService.SetWebClipDestination(libraryID, notebookID);
    } catch (err) {
      clipError = errorMessage(err);
      // 失敗したら選択欄を保存済みの値へ戻す。
      if (webClip) webClip = { ...webClip };
    } finally {
      clipSaving = false;
    }
  }

  async function clearTokens() {
    if (!webClip || clipClearing) return;
    clipClearing = true;
    clipError = '';
    try {
      webClip = await AppService.ClearWebClipTokens();
    } catch (err) {
      clipError = errorMessage(err);
    } finally {
      clipClearing = false;
    }
  }

  const themes = [
    { value: 'light', label: 'ライト', icon: Sun },
    { value: 'dark', label: 'ダーク', icon: Moon },
    { value: 'system', label: 'システム', icon: Monitor },
  ];

  function setTheme(theme: string) {
    if (theme !== appearance.theme) onChange({ ...appearance, theme });
  }

  function setAccent(accent: string) {
    if (accent.toLowerCase() !== appearance.accent.toLowerCase()) onChange({ ...appearance, accent });
  }

  function onKeydown(e: KeyboardEvent) {
    if (e.key === 'Escape') {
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
    if (e.target === e.currentTarget) onClose();
  }}
>
  <div class="dialog" class:compact class:detail-open={detailOpen} role="dialog" aria-modal="true" aria-label="設定">
    <button class="close" aria-label="閉じる" onclick={onClose}>
      <X size={16} />
    </button>

    <aside class="side">
      <h2>設定</h2>
      <nav aria-label="設定のカテゴリ">
        {#each visibleCategories as c (c.id)}
          <button
            class="nav-item"
            class:selected={category === c.id}
            aria-current={category === c.id ? 'page' : undefined}
            onclick={() => selectCategory(c.id)}
          >
            <c.icon size={16} strokeWidth={1.8} aria-hidden="true" />
            <span class="nav-label">{c.label}</span>
            {#if compact}
              <span class="chevron"><ChevronRight size={15} strokeWidth={1.8} aria-hidden="true" /></span>
            {/if}
          </button>
        {/each}
      </nav>
    </aside>

    <section class="panel" bind:this={panelEl} aria-label={activeCategory.label}>
      {#key category}
        <div class="panel-inner">
          <div class="panel-head">
            {#if compact}
              <button class="back" aria-label="カテゴリに戻る" onclick={() => (detailOpen = false)}>
                <ArrowLeft size={17} strokeWidth={2} />
              </button>
            {/if}
            <h3>{activeCategory.label}</h3>
          </div>

          {#if category === 'appearance'}
            <div class="field">
              <span class="field-label" id="theme-label">テーマ</span>
              <div class="segmented" role="group" aria-labelledby="theme-label">
                {#each themes as t (t.value)}
                  <button
                    class="segment"
                    class:selected={appearance.theme === t.value}
                    aria-pressed={appearance.theme === t.value}
                    onclick={() => setTheme(t.value)}
                  >
                    <t.icon size={14} strokeWidth={1.9} aria-hidden="true" />
                    {t.label}
                  </button>
                {/each}
              </div>
            </div>

            <div class="field">
              <span class="field-label" id="accent-label">アクセント</span>
              <div class="swatches" role="group" aria-labelledby="accent-label">
                {#each ACCENT_CHOICES as a (a.color)}
                  {@const selected = appearance.accent.toLowerCase() === a.color}
                  <button
                    class="swatch"
                    class:selected
                    style="--swatch:{a.color}"
                    aria-label={a.name}
                    aria-pressed={selected}
                    title={a.name}
                    onclick={() => setAccent(a.color)}
                  >
                    {#if selected}<Check size={14} strokeWidth={2.6} aria-hidden="true" />{/if}
                  </button>
                {/each}
              </div>
            </div>
          {:else if category === 'webclip'}
            <div class="field">
              <label class="field-label" for="clip-destination">保存先</label>
              <select
                id="clip-destination"
                class="select"
                value={clipKey}
                disabled={!webClip || clipSaving}
                onchange={(e) => void changeDestination(e.currentTarget.value)}
              >
                <option value="">Webクリップ（既定）</option>
                {#each clipChoices as c (c.libraryId + '\n' + c.notebookId)}
                  <option value={c.libraryId + '\n' + c.notebookId}>{choiceLabel(c)}</option>
                {/each}
              </select>
            </div>

            {#if webClip && webClip.pairedCount > 0}
              <div class="field">
                <span class="field-label">接続中のブラウザ</span>
                <span class="paired">
                  <span class="paired-names" title={pairedNames}>{pairedNames}</span>
                  <button class="text-button" onclick={() => void clearTokens()} disabled={clipClearing}>
                    {clipClearing ? '解除中…' : '接続を解除'}
                  </button>
                </span>
              </div>
            {/if}
            {#if clipError}
              <p class="error" role="alert">{clipError}</p>
            {/if}
          {:else if category === 'startup'}
            {#if autostart === null && autostartError}
              <p class="error" role="alert">{autostartError}</p>
            {:else if autostart}
              <div class="field">
                <span class="field-label" id="autostart-label">ログイン時に自動で起動</span>
                <button
                  class="switch"
                  class:on={autostart.enabled}
                  role="switch"
                  aria-checked={autostart.enabled}
                  aria-labelledby="autostart-label"
                  disabled={autostartBusy}
                  onclick={() => void toggleAutostart()}
                >
                  <span class="knob"></span>
                </button>
              </div>
              <p class="hint">ログイン後はウィンドウを開かずに起動します。</p>
              {#if autostartError}
                <p class="error" role="alert">{autostartError}</p>
              {/if}
            {/if}
          {:else}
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
                        onclick={() => void openDownloadPage()}
                      >
                        {androidOpening ? '開いています…' : 'ダウンロードページを開く'}
                      </button>
                    {:else}
                      <button class="update-button" onclick={() => void checkAndroidUpdate()}>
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
          {/if}
        </div>
      {/key}
    </section>
  </div>
</div>

<style>
  .overlay {
    position: fixed;
    inset: 0;
    z-index: 65;
    display: grid;
    place-items: center;
    padding: 24px;
    background: var(--overlay);
  }

  .dialog {
    animation: dialog-in 0.22s var(--ease-out);
    position: relative;
    display: grid;
    grid-template-columns: 190px minmax(0, 1fr);
    width: min(720px, 100%);
    height: min(520px, 100%);
    overflow: hidden;
    border-radius: 18px;
    background: var(--bg);
    box-shadow: var(--shadow-md);
  }

  .close {
    position: absolute;
    top: 12px;
    right: 12px;
    z-index: 2;
    display: grid;
    place-items: center;
    width: 28px;
    height: 28px;
    border-radius: 50%;
    color: var(--text-tertiary);
  }

  .close:hover {
    background: var(--bg-hover);
    color: var(--text);
  }

  .side {
    display: flex;
    flex-direction: column;
    min-height: 0;
    padding: 20px 10px 12px;
    overflow-y: auto;
    background: var(--bg-sidebar);
    border-right: 1px solid var(--border);
  }

  h2 {
    margin: 2px 10px 14px;
    font-size: 17px;
    font-weight: 700;
    letter-spacing: -0.01em;
  }

  nav {
    display: flex;
    flex-direction: column;
    gap: 2px;
  }

  .nav-item {
    display: flex;
    align-items: center;
    gap: 9px;
    width: 100%;
    padding: 8px 10px;
    border-radius: 8px;
    color: var(--text-secondary);
    font-size: 13px;
    text-align: left;
    white-space: nowrap;
    transition: background 0.12s ease, color 0.12s ease;
  }

  .nav-item:hover {
    background: var(--bg-hover);
    color: var(--text);
  }

  .nav-item.selected {
    background: var(--bg-active);
    color: var(--accent-ink);
    font-weight: 600;
  }

  .nav-label {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .chevron {
    display: grid;
    place-items: center;
    flex-shrink: 0;
    margin-left: auto;
    opacity: 0.55;
  }

  .panel {
    min-width: 0;
    min-height: 0;
    padding: 22px 26px 24px;
    overflow-y: auto;
    background: var(--bg);
    scroll-behavior: smooth;
  }

  .panel-inner {
    animation: panel-in 0.18s var(--ease-out);
  }

  .panel-head {
    display: flex;
    align-items: center;
    gap: 6px;
    min-height: 28px;
    margin-bottom: 16px;
    padding-right: 28px;
  }

  .panel-head h3 {
    margin: 0;
    font-size: 16px;
    font-weight: 700;
    letter-spacing: -0.01em;
  }

  .back {
    display: grid;
    place-items: center;
    flex-shrink: 0;
    width: 28px;
    height: 28px;
    margin-left: -6px;
    border-radius: 8px;
    color: var(--text-secondary);
  }

  .back:hover {
    background: var(--bg-hover);
    color: var(--text);
  }

  .field {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    min-height: 36px;
  }

  .field + .field {
    margin-top: 10px;
  }

  .field-label {
    font-size: 13.5px;
    color: var(--text);
  }

  .segmented {
    display: inline-flex;
    padding: 2px;
    border-radius: 9px;
    background: var(--bg-field);
  }

  .segment {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    height: 28px;
    padding: 0 10px;
    border-radius: 7px;
    font-size: 12.5px;
    color: var(--text-secondary);
    white-space: nowrap;
  }

  .segment:hover {
    color: var(--text);
  }

  .segment.selected {
    background: var(--bg);
    color: var(--accent-ink);
    font-weight: 600;
    box-shadow: var(--shadow-sm);
  }

  .swatches {
    display: flex;
    align-items: center;
    gap: 7px;
  }

  .swatch {
    display: grid;
    place-items: center;
    width: 26px;
    height: 26px;
    border-radius: 50%;
    background: var(--swatch);
    color: #fff;
    box-shadow: inset 0 0 0 1px rgba(0, 0, 0, 0.08);
    transition: transform 0.08s ease;
  }

  .swatch:hover {
    transform: scale(1.08);
  }

  .swatch.selected {
    box-shadow: 0 0 0 2px var(--bg), 0 0 0 4px var(--swatch);
  }

  .select {
    min-width: 0;
    max-width: 240px;
    height: 30px;
    padding: 0 8px;
    border: 1px solid var(--border);
    border-radius: 8px;
    background: var(--bg-field);
    color: var(--text);
    font-size: 12.5px;
    text-overflow: ellipsis;
  }

  .select:disabled {
    opacity: 0.55;
  }

  .paired {
    display: flex;
    align-items: center;
    justify-content: flex-end;
    gap: 10px;
    min-width: 0;
  }

  .paired-names {
    min-width: 0;
    overflow: hidden;
    color: var(--text-secondary);
    font-size: 12.5px;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .text-button {
    flex-shrink: 0;
    padding: 4px 6px;
    border-radius: 6px;
    font-size: 12px;
    color: var(--accent-ink);
  }

  .text-button:hover:not(:disabled) {
    background: var(--bg-hover);
  }

  .switch {
    position: relative;
    flex-shrink: 0;
    width: 38px;
    height: 22px;
    border-radius: 999px;
    background: var(--border-strong);
    transition: background 0.16s ease;
  }

  .switch.on {
    background: var(--accent);
  }

  .switch .knob {
    position: absolute;
    top: 2px;
    left: 2px;
    width: 18px;
    height: 18px;
    border-radius: 50%;
    background: var(--on-accent);
    box-shadow: var(--shadow-sm);
    transition: transform 0.16s var(--ease-out);
  }

  .switch.on .knob {
    transform: translateX(16px);
  }

  .switch:disabled {
    opacity: 0.55;
  }

  .hint {
    margin: 10px 0 0;
    font-size: 12px;
    line-height: 1.65;
    color: var(--text-tertiary);
  }

  .error {
    margin: 10px 0 0;
    font-size: 12px;
    color: var(--accent-ink);
  }

  dl {
    margin: 0;
  }

  .info-row {
    display: flex;
    gap: 12px;
    align-items: baseline;
    padding: 4px 0;
    font-size: 12.5px;
  }

  dt {
    flex-shrink: 0;
    width: 88px;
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
    gap: 6px 10px;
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
    font-size: 12.5px;
    font-variant-numeric: tabular-nums;
    color: var(--text-secondary);
    white-space: nowrap;
  }

  .update-button {
    flex-shrink: 0;
    height: 28px;
    padding: 0 10px;
    border: 1px solid var(--border);
    border-radius: 8px;
    background: var(--bg);
    color: var(--text);
    font-size: 12.5px;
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
    background: var(--accent);
    color: var(--on-accent);
    font-weight: 600;
  }

  .update-button.primary:hover:not(:disabled) {
    background: var(--accent-hover);
  }

  .update-button:disabled {
    opacity: 0.55;
  }

  .update-status {
    margin-top: 12px;
  }

  .update-message {
    margin: 0;
    font-size: 12.5px;
    line-height: 1.65;
    color: var(--text-secondary);
  }

  .update-message.error {
    color: var(--accent-ink);
  }

  .update-progress {
    display: flex;
    align-items: center;
    gap: 10px;
    margin-top: 8px;
  }

  .update-track {
    flex: 1;
    height: 4px;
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

  .update-percent {
    min-width: 34px;
    font-size: 11.5px;
    font-variant-numeric: tabular-nums;
    color: var(--text-secondary);
    text-align: right;
  }

  .update-notes {
    margin-top: 10px;
  }

  .update-notes h4 {
    margin: 0 0 6px;
    font-size: 11.5px;
    font-weight: 600;
    letter-spacing: 0.02em;
    color: var(--text-tertiary);
  }

  .update-notes p {
    margin: 0;
    max-height: 120px;
    overflow-y: auto;
    padding: 10px 12px;
    border: 1px solid var(--border);
    border-radius: var(--radius-md);
    background: var(--bg-plain);
    font-size: 12.5px;
    line-height: 1.7;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }

  .quit-row {
    display: flex;
    align-items: center;
    gap: 12px;
    margin-top: 20px;
    padding-top: 16px;
    border-top: 1px solid var(--border);
  }

  .quit-row .hint {
    margin: 0;
  }

  .quit-button {
    flex-shrink: 0;
    height: 30px;
    padding: 0 12px;
    border: 1px solid var(--border);
    border-radius: 8px;
    font-size: 12.5px;
    color: var(--text-secondary);
  }

  .quit-button:hover {
    background: var(--bg-hover);
    color: var(--text);
  }

  /* 狭い画面ではカテゴリ一覧と内容を1ペインずつで切り替える。 */
  .dialog.compact {
    grid-template-columns: minmax(0, 1fr);
    width: min(460px, 100%);
  }

  .dialog.compact .side {
    padding: 20px 12px 14px;
    border-right: 0;
  }

  .dialog.compact .nav-item {
    padding: 11px 12px;
    border-radius: 10px;
    font-size: 14px;
  }

  .dialog.compact:not(.detail-open) .panel {
    display: none;
  }

  .dialog.compact.detail-open .side {
    display: none;
  }

  .dialog.compact .panel {
    padding: 20px 18px 22px;
  }

  @keyframes panel-in {
    from {
      opacity: 0;
      transform: translateY(3px);
    }
    to {
      opacity: 1;
      transform: translateY(0);
    }
  }

  @media (max-width: 840px) {
    .overlay {
      padding: 14px;
    }

    .field {
      flex-wrap: wrap;
      gap: 8px;
    }
  }
</style>
