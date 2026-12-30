<script lang="ts">
  import { Check, Monitor, Moon, Sun } from '@lucide/svelte';
  import { ACCENT_CHOICES, type AppearanceValue } from './appearance';

  interface Props {
    appearance: AppearanceValue;
    onChange: (next: AppearanceValue) => void;
  }

  let { appearance, onChange }: Props = $props();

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
</script>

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
        <t.icon size={16} strokeWidth={1.9} aria-hidden="true" />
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
        {#if selected}<Check size={16} strokeWidth={1.9} aria-hidden="true" />{/if}
      </button>
    {/each}
  </div>
</div>

<style>
  .field {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    min-height: 40px;
  }

  .field + .field {
    margin-top: 8px;
  }

  .field-label {
    font-size: var(--fs-sm);
    color: var(--text);
  }

  .segmented {
    display: inline-flex;
    padding: 4px;
    border-radius: var(--radius-md);
    background: var(--bg-field);
  }

  .segment {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    height: 32px;
    padding: 0 8px;
    border-radius: var(--radius-sm);
    font-size: var(--fs-sm);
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
    gap: 8px;
  }

  .swatch {
    display: grid;
    place-items: center;
    width: 24px;
    height: 24px;
    border-radius: 50%;
    background: var(--swatch);
    color: var(--on-accent);
    box-shadow: var(--shadow-ring);
    transition: transform 0.08s ease;
  }

  .swatch:hover {
    transform: scale(1.08);
  }

  .swatch.selected {
    box-shadow: 0 0 0 2px var(--bg), 0 0 0 4px var(--swatch);
  }

  @media (max-width: 840px) {
    .field {
      flex-wrap: wrap;
      gap: 8px;
    }
  }

  @media (pointer: coarse) {
    .segment {
      height: var(--tap);
      font-size: var(--fs-md);
    }

    .swatches {
      gap: 12px;
    }

    .swatch {
      width: 32px;
      height: 32px;
    }

    /* 色見本の見た目は変えず、指で押せる範囲だけを広げる。 */
    .swatch {
      position: relative;
    }

    .swatch::after {
      content: '';
      position: absolute;
      inset: -8px;
    }
  }
</style>
