<script lang="ts">
  import type { ToolbarItem } from './editorToolbarState.svelte';

  interface Props {
    items: ToolbarItem[];
  }

  let { items }: Props = $props();
</script>

<div class="toolbar" role="toolbar" aria-label="書式">
  {#each items as item, index (item.kind === 'separator' ? `sep-${index}` : item.label)}
    {#if item.kind === 'separator'}
      <span class="tool-sep" aria-hidden="true"></span>
    {:else}
      {@const Icon = item.icon}
      <button
        class="tool-btn"
        class:is-active={item.pressed}
        tabindex="-1"
        title={item.title}
        aria-label={item.label}
        aria-pressed={item.pressed}
        disabled={item.disabled}
        onclick={item.run}
      >
        <Icon size={16} />
      </button>
    {/if}
  {/each}
</div>

<style>
  .toolbar {
    display: flex;
    flex-shrink: 0;
    flex-wrap: wrap;
    align-items: center;
    justify-content: center;
    gap: 4px;
    padding: 8px 16px;
    border-top: 1px solid var(--border);
    background: var(--bg);
  }

  .tool-btn {
    display: grid;
    place-items: center;
    width: 32px;
    height: 32px;
    border-radius: var(--radius-sm);
    color: var(--text-secondary);
    transition: background 0.1s ease, color 0.1s ease, transform 0.1s ease;
  }

  .tool-btn:hover:not(:disabled) {
    background: var(--bg-hover);
    color: var(--text);
  }

  .tool-btn:active:not(:disabled) {
    transform: scale(0.86);
  }

  .tool-btn.is-active {
    background: var(--accent-soft);
    color: var(--accent-ink);
  }

  .tool-btn:disabled {
    opacity: 0.35;
  }

  .tool-sep {
    width: 1px;
    height: 16px;
    margin: 0 8px;
    background: var(--border);
  }

  @media (max-width: 840px) {
    /* 狭い画面では書式ボタンを 9 個 × 2 段に並べる。 */
    .toolbar {
      display: grid;
      grid-template-columns: repeat(9, minmax(0, 1fr));
      gap: 4px;
      padding: 8px 8px;
    }

    .tool-sep {
      display: none;
    }

    .tool-btn {
      justify-self: center;
      width: 100%;
      max-width: 44px;
      height: 40px;
      border-radius: var(--radius-md);
    }

    .tool-btn :global(svg) {
      width: 24px;
      height: 24px;
    }
  }

  @media (pointer: coarse) {
    .tool-btn {
      width: var(--tap);
      height: var(--tap);
    }

    .tool-btn :global(svg) {
      width: 20px;
      height: 20px;
    }
  }

  /* 狭い画面のタッチ操作では 7 列 × 3 段にして、1 つのボタンを 48px 以上にする。 */
  @media (max-width: 840px) and (pointer: coarse) {
    .toolbar {
      grid-template-columns: repeat(7, minmax(0, 1fr));
      gap: 0;
      padding: 8px 4px;
    }

    .tool-btn {
      justify-self: center;
      width: 100%;
      max-width: var(--tap);
      height: var(--tap);
    }
  }
</style>
