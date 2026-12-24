<script lang="ts">
  import { ContextMenu } from 'bits-ui';
  import { onDestroy, type Snippet } from 'svelte';
  import ContextMenuContent, { type MenuEntry } from './ContextMenuContent.svelte';
  import { MEMO_DRAG_MIME } from './memoDrag';

  interface Props {
    selected: boolean;
    title: string;
    date: string;
    snippet: string;
    /** 一覧に出すタグ。先頭の2つだけを出し、残りは件数にする。 */
    tags?: string[];
    placeholder: string;
    menuItems: MenuEntry[];
    onSelect: () => void;
    /** 値があるときだけ、行をドラッグして移動できる。値はメモの ID。 */
    dragId?: string;
    dragging?: boolean;
    onDragStart?: (id: string) => void;
    onDragEnd?: () => void;
    children?: Snippet;
  }

  let {
    selected,
    title,
    date,
    snippet,
    tags = [],
    placeholder,
    menuItems,
    onSelect,
    dragId = '',
    dragging = false,
    onDragStart,
    onDragEnd,
    children,
  }: Props = $props();

  // 行全体の代わりに、タイトルだけの小さな札をポインタに付ける。
  // ノートブックの一覧を札で覆わないようにするため。
  let dragGhost: HTMLElement | null = null;

  function removeGhost() {
    dragGhost?.remove();
    dragGhost = null;
  }

  onDestroy(() => {
    // ドラッグしていない行が消えただけのときに、別の行のドラッグを終わらせない。
    if (dragGhost) {
      removeGhost();
      onDragEnd?.();
    }
  });

  function handleDragStart(e: DragEvent) {
    if (!dragId || !e.dataTransfer) return;
    e.dataTransfer.setData(MEMO_DRAG_MIME, dragId);
    e.dataTransfer.effectAllowed = 'move';
    removeGhost();
    dragGhost = document.createElement('div');
    dragGhost.className = 'memo-drag-ghost';
    dragGhost.setAttribute('aria-hidden', 'true');
    dragGhost.textContent = title || '無題';
    document.body.appendChild(dragGhost);
    e.dataTransfer.setDragImage(dragGhost, 14, 14);
    onDragStart?.(dragId);
  }

  function handleDragEnd() {
    removeGhost();
    onDragEnd?.();
  }
</script>

<ContextMenu.Root>
  <ContextMenu.Trigger class="ctx-trigger">
    <button
      class="list-row"
      class:selected
      class:dragging
      role="option"
      aria-selected={selected}
      draggable={dragId !== ''}
      onclick={() => onSelect()}
      oncontextmenu={() => onSelect()}
      ondragstart={handleDragStart}
      ondragend={handleDragEnd}
    >
      <span class="list-row-top">
        <span class="list-row-title" class:untitled={!title}>{title || '無題'}</span>
        <span class="list-row-date">{date}</span>
      </span>
      <span class="list-row-snippet">{snippet || placeholder}</span>
      {#if tags.length > 0}
        <span class="list-row-tags">
          {#each tags.slice(0, 2) as tag (tag)}
            <span class="list-row-tag">#{tag}</span>
          {/each}
          {#if tags.length > 2}
            <span class="list-row-tag-more">+{tags.length - 2}</span>
          {/if}
        </span>
      {/if}
      {@render children?.()}
    </button>
  </ContextMenu.Trigger>
  <ContextMenuContent items={menuItems} />
</ContextMenu.Root>
