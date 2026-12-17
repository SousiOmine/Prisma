<script lang="ts">
  import { Check, Monitor, Moon, Sun, X } from '@lucide/svelte';
  import { ACCENT_CHOICES, type AppearanceValue } from './appearance';

  interface Props {
    appearance: AppearanceValue;
    configDir: string;
    dataDir: string;
    version: string;
    onChange: (next: AppearanceValue) => void;
    onClose: () => void;
  }

  let { appearance, configDir, dataDir, version, onChange, onClose }: Props = $props();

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
