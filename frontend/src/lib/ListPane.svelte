<script lang="ts">
  import { PanelLeft } from '@lucide/svelte';
  import type { Snippet } from 'svelte';

  interface Props {
    ariaLabel: string;
    listLabel: string;
    title: string;
    count: number;
    loading: boolean;
    variant?: 'note' | 'trash';
    narrow?: boolean;
    onMenu?: () => void;
    showHeadActions?: boolean;
    headActions?: Snippet;
    toolbar?: Snippet;
    children?: Snippet;
    fab?: Snippet;
  }

  let {
    ariaLabel,
    listLabel,
    title,
    count,
    loading,
    variant = 'note',
    narrow = false,
    onMenu,
    showHeadActions = true,
    headActions,
    toolbar,
    children,
    fab,
  }: Props = $props();
</script>

<section
  class="list-pane"
  class:note-list={variant === 'note'}
  class:trash-list={variant === 'trash'}
  aria-label={ariaLabel}
>
  <header class="list-head">
    {#if narrow}
      <button
        class="list-menu-btn"
        aria-label="ライブラリとノートブック"
        title="ライブラリとノートブック"
        onclick={onMenu}
      >
        <PanelLeft size={17} />
      </button>
    {/if}
    <div class="list-head-text">
      <h1 class="list-title">{title}</h1>
      <p class="list-count">{count}件</p>
    </div>
    {#if headActions && showHeadActions}
      <div class="list-head-actions">
        {@render headActions()}
      </div>
    {/if}
  </header>

  {@render toolbar?.()}

  <div class="list-scroll" role="listbox" aria-label={listLabel} aria-busy={loading}>
    {@render children?.()}
  </div>

  {@render fab?.()}
</section>
