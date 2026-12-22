<script module lang="ts">
  import type { LucideIcon } from '@lucide/svelte';

  export interface MenuEntry {
    label: string;
    icon: LucideIcon;
    danger?: boolean;
    separatorBefore?: boolean;
    onSelect: () => void;
  }
</script>

<script lang="ts">
  import { ContextMenu } from 'bits-ui';

  interface Props {
    items: MenuEntry[];
    compact?: boolean;
  }

  let { items, compact = false }: Props = $props();
</script>

<ContextMenu.Portal>
  <ContextMenu.Content class={compact ? 'ctx-menu compact' : 'ctx-menu'} sideOffset={4}>
    {#each items as item (item.label)}
      {@const Icon = item.icon}
      {#if item.separatorBefore}
        <ContextMenu.Separator class="ctx-menu-separator" />
      {/if}
      <ContextMenu.Item
        class={item.danger ? 'ctx-menu-item danger' : 'ctx-menu-item'}
        textValue={item.label}
        onSelect={item.onSelect}
      >
        <Icon size={15} strokeWidth={1.9} aria-hidden="true" />
        <span>{item.label}</span>
      </ContextMenu.Item>
    {/each}
  </ContextMenu.Content>
</ContextMenu.Portal>
