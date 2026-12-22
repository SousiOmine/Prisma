<script lang="ts">
  import { ContextMenu } from 'bits-ui';
  import type { Snippet } from 'svelte';
  import ContextMenuContent, { type MenuEntry } from './ContextMenuContent.svelte';

  interface Props {
    selected: boolean;
    title: string;
    date: string;
    snippet: string;
    placeholder: string;
    menuItems: MenuEntry[];
    onSelect: () => void;
    children?: Snippet;
  }

  let { selected, title, date, snippet, placeholder, menuItems, onSelect, children }: Props = $props();
</script>

<ContextMenu.Root>
  <ContextMenu.Trigger class="ctx-trigger">
    <button
      class="list-row"
      class:selected
      role="option"
      aria-selected={selected}
      onclick={() => onSelect()}
      oncontextmenu={() => onSelect()}
    >
      <span class="list-row-top">
        <span class="list-row-title" class:untitled={!title}>{title || '無題'}</span>
        <span class="list-row-date">{date}</span>
      </span>
      <span class="list-row-snippet">{snippet || placeholder}</span>
      {@render children?.()}
    </button>
  </ContextMenu.Trigger>
  <ContextMenuContent items={menuItems} />
</ContextMenu.Root>
