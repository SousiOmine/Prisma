<script lang="ts">
  import type { CellMenuPosition, TableMenuAction } from './editorCellMenu.svelte';

  interface Props {
    menu: CellMenuPosition | null;
    onAction: (action: TableMenuAction) => void;
    onClose: () => void;
  }

  let { menu, onAction, onClose }: Props = $props();
</script>

{#if menu}
  <div class="cell-menu-backdrop" role="presentation" onpointerdown={onClose}></div>
  <div class="cell-menu" role="menu" aria-label="セルの操作" style={`left:${menu.left}px; top:${menu.top}px`}>
    <button class="cell-menu-item" role="menuitem" onclick={() => onAction('rowBefore')}>上に行を追加</button>
    <button class="cell-menu-item" role="menuitem" onclick={() => onAction('rowAfter')}>下に行を追加</button>
    <button class="cell-menu-item" role="menuitem" onclick={() => onAction('colBefore')}>左に列を追加</button>
    <button class="cell-menu-item" role="menuitem" onclick={() => onAction('colAfter')}>右に列を追加</button>
    <span class="cell-menu-sep" aria-hidden="true"></span>
    <button class="cell-menu-item" role="menuitem" onclick={() => onAction('rowDelete')}>この行を削除</button>
    <button class="cell-menu-item" role="menuitem" onclick={() => onAction('colDelete')}>この列を削除</button>
    <span class="cell-menu-sep" aria-hidden="true"></span>
    <button class="cell-menu-item danger" role="menuitem" onclick={() => onAction('tableDelete')}>表を削除</button>
  </div>
{/if}

<style>
  .cell-menu-backdrop {
    position: fixed;
    inset: 0;
    z-index: 80;
  }

  .cell-menu {
    position: fixed;
    z-index: 85;
    min-width: 200px;
    animation: menu-in 0.15s var(--ease-out);
    padding: 8px;
    border: 1px solid var(--border);
    border-radius: var(--radius-md);
    background: var(--bg);
    box-shadow: var(--shadow-md);
  }

  .cell-menu-item {
    display: flex;
    align-items: center;
    width: 100%;
    padding: 8px 8px;
    border-radius: var(--radius-sm);
    font-size: var(--fs-sm);
    color: var(--text);
    text-align: left;
    transition: background 0.1s ease;
  }

  .cell-menu-item:hover {
    background: var(--bg-hover);
  }

  .cell-menu-item.danger {
    color: var(--danger-ink);
  }

  .cell-menu-sep {
    display: block;
    height: 1px;
    margin: 8px 8px;
    background: var(--border);
  }

  @media (pointer: coarse) {
    .cell-menu-item {
      min-height: var(--tap);
    }
  }
</style>
