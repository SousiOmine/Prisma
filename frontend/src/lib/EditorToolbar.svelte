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
        <Icon size={17} />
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
    gap: 1px;
    padding: 6px 14px;
    border-top: 1px solid var(--border);
    background: var(--bg);
  }

  .tool-btn {
    display: grid;
    place-items: center;
    width: 30px;
    height: 30px;
    border-radius: 7px;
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
    height: 18px;
    margin: 0 5px;
    background: var(--border);
  }

  @media (max-width: 840px) {
    /* 狭い画面では書式ボタンを 9 個 × 2 段に並べる。 */
    .toolbar {
      display: grid;
      grid-template-columns: repeat(9, minmax(0, 1fr));
      gap: 2px;
      padding: 6px 4px;
    }

    .tool-sep {
      display: none;
    }

    .tool-btn {
      justify-self: center;
      width: 100%;
      max-width: 44px;
      height: 40px;
      border-radius: 11px;
    }

    .tool-btn :global(svg) {
      width: 20px;
      height: 20px;
    }
  }
</style>
