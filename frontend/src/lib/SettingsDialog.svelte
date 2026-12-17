<script lang="ts">
  import { onMount } from 'svelte';
  import { Check, Monitor, Moon, Sun, X } from '@lucide/svelte';
  import { AppService } from '../../bindings/github.com/SousiOmine/Prisma';
  import type { WebClipSettings } from '../../bindings/github.com/SousiOmine/Prisma/internal/core/models';
  import type { AutostartStatus } from '../../bindings/github.com/SousiOmine/Prisma/models';
  import { ACCENT_CHOICES, type AppearanceValue } from './appearance';
  import { errorMessage } from './format';

  interface Props {
    appearance: AppearanceValue;
    configDir: string;
    dataDir: string;
    version: string;
    canQuit: boolean;
    onChange: (next: AppearanceValue) => void;
    onQuit: () => void;
    onClose: () => void;
  }

  let { appearance, configDir, dataDir, version, canQuit, onChange, onQuit, onClose }: Props = $props();

  let webClip = $state<WebClipSettings | null>(null);
  let clipError = $state('');
  let clipSaving = $state(false);
  let clipClearing = $state(false);

  let autostart = $state<AutostartStatus | null>(null);
  let autostartBusy = $state(false);
  let autostartError = $state('');

  const clipKey = $derived.by(() => {
    if (!webClip || !webClip.storedNotebookId) return '';
    return webClip.storedLibraryId + '\n' + webClip.storedNotebookId;
  });
  const multiLibrary = $derived.by(() => new Set((webClip?.choices ?? []).map((c) => c.libraryId)).size > 1);

  onMount(() => {
    void loadWebClip();
    void loadAutostart();
  });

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

  function choiceLabel(c: { libraryName: string; relPath: string }): string {
    return multiLibrary ? `${c.libraryName} / ${c.relPath}` : c.relPath;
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
  <div class="dialog" role="dialog" aria-modal="true" aria-labelledby="settings-title">
    <button class="close" aria-label="閉じる" onclick={onClose}>
      <X size={16} />
    </button>

    <h2 id="settings-title">設定</h2>

    <section>
      <h3>外観</h3>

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
    </section>

    <section>
      <h3>ウェブクリップ</h3>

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
          {#each webClip?.choices ?? [] as c (c.libraryId + '\n' + c.notebookId)}
            <option value={c.libraryId + '\n' + c.notebookId}>{choiceLabel(c)}</option>
          {/each}
        </select>
      </div>
      <p class="caption">
        ブラウザ拡張で保存したページの保存先です。既定では「Webクリップ」ノートブックを自動作成して保存します。
      </p>
      {#if webClip && webClip.pairedCount > 0}
        <div class="paired-row">
          <span>接続中のブラウザ {webClip.pairedCount}件</span>
          <button class="text-button" onclick={() => void clearTokens()} disabled={clipClearing}>
            {clipClearing ? '解除中…' : '接続を解除'}
          </button>
        </div>
      {/if}
      {#if clipError}
        <p class="error" role="alert">{clipError}</p>
      {/if}
    </section>

    {#if autostart && autostart.supported}
      <section>
        <h3>起動</h3>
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
        <p class="caption">オンにすると、OSにログインしたときにウィンドウを表示せずバックグラウンドで起動します。</p>
        {#if autostartError}
          <p class="error" role="alert">{autostartError}</p>
        {/if}
      </section>
    {/if}

    <section class="about">
      <h3>この端末</h3>
      <dl>
        <div class="info-row">
          <dt>バージョン</dt>
          <dd>{version || '—'}</dd>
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
      <p class="caption">外観の設定はこの端末だけに保存されます。</p>
      {#if canQuit}
        <div class="quit-row">
          <button class="quit-button" onclick={onQuit}>Prismaを終了</button>
          <span class="caption">ウィンドウを閉じてもバックグラウンドで動き続けます。</span>
        </div>
      {/if}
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
    width: min(460px, 100%);
    max-height: 100%;
    overflow-y: auto;
    padding: 22px 22px 20px;
    border-radius: 18px;
    background: var(--bg);
    box-shadow: var(--shadow-md);
  }

  .close {
    position: absolute;
    top: 14px;
    right: 14px;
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

  h2 {
    margin: 0 0 16px;
    font-size: 18px;
    font-weight: 700;
    letter-spacing: -0.01em;
  }

  h3 {
    margin: 0 0 10px;
    font-size: 12px;
    font-weight: 600;
    letter-spacing: 0.02em;
    color: var(--text-secondary);
  }

  section + section {
    margin-top: 20px;
    padding-top: 16px;
    border-top: 1px solid var(--border);
  }

  .field {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    min-height: 36px;
  }

  .field + .field {
    margin-top: 8px;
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

  dl {
    margin: 0;
  }

  .info-row {
    display: flex;
    gap: 12px;
    align-items: baseline;
    padding: 3px 0;
    font-size: 12px;
  }

  dt {
    flex-shrink: 0;
    width: 92px;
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

  .caption {
    margin: 12px 0 0;
    font-size: 11.5px;
    color: var(--text-tertiary);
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

  .select {
    min-width: 0;
    max-width: 250px;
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

  .paired-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    margin-top: 10px;
    font-size: 12.5px;
    color: var(--text-secondary);
  }

  .text-button {
    padding: 4px 6px;
    border-radius: 6px;
    font-size: 12px;
    color: var(--accent-ink);
  }

  .text-button:hover:not(:disabled) {
    background: var(--bg-hover);
  }

  .error {
    margin: 8px 0 0;
    font-size: 12px;
    color: var(--accent-ink);
  }

  .quit-row {
    display: flex;
    align-items: center;
    gap: 10px;
    margin-top: 14px;
  }

  .quit-row .caption {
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
