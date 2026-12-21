<script lang="ts">
  import { ContextMenu } from 'bits-ui';
  import { FolderInput, PanelLeft, RotateCcw, Trash2 } from '@lucide/svelte';
  import type { TrashEntry } from '../../bindings/github.com/SousiOmine/Prisma/internal/core/models';
  import { formatListDate } from './format';

  interface Props {
    entries: TrashEntry[];
    selectedName: string;
    loading: boolean;
    narrow?: boolean;
    onSelect: (name: string) => void;
    onRestore: (name: string) => void;
    onDelete: (entry: TrashEntry) => void;
    onEmpty: () => void;
    onMenu?: () => void;
  }

  let {
    entries,
    selectedName,
    loading,
    narrow = false,
    onSelect,
    onRestore,
    onDelete,
    onEmpty,
    onMenu,
  }: Props = $props();

  function originText(entry: TrashEntry): string {
    return entry.origin ? entry.origin.split('/').join(' / ') : '未分類';
  }
</script>

<section class="list-pane" aria-label="ごみ箱">
  <header class="list-head">
    {#if narrow}
      <button class="icon-btn menu-btn" aria-label="ライブラリとノートブック" title="ライブラリとノートブック" onclick={onMenu}>
        <PanelLeft size={17} />
      </button>
    {/if}
    <div class="head-text">
      <h1 class="list-title">ごみ箱</h1>
      <p class="list-count">{entries.length}件</p>
    </div>
    {#if entries.length > 0}
      <div class="head-actions">
        <button class="empty-btn" title="ごみ箱を空にする" onclick={onEmpty}>
          <Trash2 size={14} strokeWidth={1.9} aria-hidden="true" />
          <span>空にする</span>
        </button>
      </div>
    {/if}
  </header>

  <div class="list-scroll" role="listbox" aria-label="ごみ箱のメモ" aria-busy={loading}>
    {#each entries as e (e.name)}
      <ContextMenu.Root>
        <ContextMenu.Trigger class="note-context-trigger">
          <button
            class="note-row trash-row"
            class:selected={e.name === selectedName}
            role="option"
            aria-selected={e.name === selectedName}
            onclick={() => onSelect(e.name)}
            oncontextmenu={() => onSelect(e.name)}
          >
            <span class="row-top">
              <span class="row-title" class:untitled={!e.title}>{e.title || '無題'}</span>
              <span class="row-date">{formatListDate(e.deletedAt)}</span>
            </span>
            <span class="row-snippet">{e.snippet || '本文はありません'}</span>
            <span class="row-origin">
              <FolderInput size={12} strokeWidth={1.8} aria-hidden="true" />
              <span>{originText(e)}</span>
            </span>
          </button>
        </ContextMenu.Trigger>
        <ContextMenu.Portal>
          <ContextMenu.Content class="trash-context-menu" sideOffset={4}>
            <ContextMenu.Item class="trash-menu-item" textValue="元に戻す" onSelect={() => onRestore(e.name)}>
              <RotateCcw size={15} strokeWidth={1.9} aria-hidden="true" />
              <span>元に戻す</span>
            </ContextMenu.Item>
            <ContextMenu.Separator class="trash-menu-separator" />
            <ContextMenu.Item class="trash-menu-item danger" textValue="完全に削除" onSelect={() => onDelete(e)}>
              <Trash2 size={15} strokeWidth={1.9} aria-hidden="true" />
              <span>完全に削除</span>
            </ContextMenu.Item>
          </ContextMenu.Content>
        </ContextMenu.Portal>
      </ContextMenu.Root>
    {:else}
      {#if !loading}
        <div class="empty">
          <span class="empty-icon"><Trash2 size={22} strokeWidth={1.6} /></span>
          <p>ごみ箱は空です</p>
        </div>
      {/if}
    {/each}
  </div>
</section>

<style>
  .list-pane {
    position: relative;
    display: flex;
    flex-direction: column;
    min-width: 0;
    min-height: 0;
    height: 100%;
    background: var(--bg);
    border-right: 1px solid var(--border);
  }

  .list-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    padding: 20px 14px 12px 18px;
  }

  .head-text {
    flex: 1;
    min-width: 0;
  }

  .menu-btn {
    flex-shrink: 0;
    margin-left: -2px;
  }

  .list-title {
    margin: 0;
    overflow: hidden;
    font-size: 20px;
    font-weight: 700;
    letter-spacing: -0.015em;
    line-height: 1.25;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .list-count {
    margin: 3px 0 0;
    font-size: 11.5px;
    color: var(--text-tertiary);
    font-variant-numeric: tabular-nums;
  }

  .head-actions {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-shrink: 0;
  }

  .icon-btn {
    display: grid;
    place-items: center;
    width: 30px;
    height: 30px;
    border-radius: 50%;
    color: var(--text-tertiary);
    transition: background 0.12s ease, color 0.12s ease;
  }

  .icon-btn:hover {
    background: var(--bg-hover);
    color: var(--text);
  }

  .icon-btn:active {
    transform: scale(0.9);
  }

  .empty-btn {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    height: 28px;
    padding: 0 9px;
    border-radius: 8px;
    font-size: 12px;
    font-weight: 500;
    color: var(--text-secondary);
    transition: background 0.12s ease, color 0.12s ease;
  }

  .empty-btn:hover {
    background: var(--bg-hover);
    color: var(--accent-ink);
  }

  .list-scroll {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding: 2px 8px 20px;
  }

  :global(.note-context-trigger) {
    width: 100%;
  }

  :global(.trash-context-menu) {
    z-index: 60;
    animation: menu-in 0.16s var(--ease-out);
    min-width: 208px;
    padding: 5px;
    border: 1px solid var(--border);
    border-radius: 12px;
    background: var(--bg);
    box-shadow: var(--shadow-md);
  }

  :global(.trash-menu-item) {
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
    padding: 7px 9px;
    border-radius: 8px;
    font-size: 13px;
    color: var(--text);
    user-select: none;
  }

  :global(.trash-menu-item[data-highlighted]) {
    background: var(--bg-hover);
  }

  :global(.trash-menu-item.danger) {
    color: var(--accent-ink);
  }

  :global(.trash-menu-item svg) {
    flex-shrink: 0;
    opacity: 0.78;
  }

  :global(.trash-menu-separator) {
    height: 1px;
    margin: 4px 7px;
    background: var(--border);
  }

  .note-row {
    display: block;
    width: 100%;
    margin-bottom: 2px;
    padding: 10px 12px 11px;
    border-radius: 11px;
    transition: background 0.12s ease, transform 0.1s ease;
  }

  .note-row:hover {
    background: var(--bg-hover);
  }

  .note-row:active {
    transform: scale(0.992);
  }

  .note-row.selected,
  .note-row.selected:hover {
    background: var(--bg-active);
  }

  .row-top {
    display: flex;
    align-items: baseline;
    gap: 8px;
  }

  .row-title {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    font-size: 14px;
    font-weight: 600;
    letter-spacing: -0.005em;
    color: var(--text);
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .row-title.untitled {
    font-weight: 500;
    color: var(--text-secondary);
  }

  .row-date {
    flex-shrink: 0;
    font-size: 11.5px;
    color: var(--text-tertiary);
    font-variant-numeric: tabular-nums;
  }

  .row-snippet {
    display: -webkit-box;
    margin-top: 3px;
    overflow: hidden;
    font-size: 12.5px;
    line-height: 1.5;
    color: var(--text-secondary);
    line-clamp: 2;
    -webkit-line-clamp: 2;
    -webkit-box-orient: vertical;
    overflow-wrap: anywhere;
  }

  .row-origin {
    display: flex;
    align-items: center;
    gap: 4px;
    margin-top: 4px;
    overflow: hidden;
    font-size: 11px;
    color: var(--text-tertiary);
    white-space: nowrap;
  }

  .row-origin :global(svg) {
    flex-shrink: 0;
  }

  .row-origin span {
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .empty {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 10px;
    padding: 46px 22px 20px;
    text-align: center;
    color: var(--text-tertiary);
    font-size: 13px;
  }

  .empty-icon {
    display: grid;
    place-items: center;
    width: 46px;
    height: 46px;
    border-radius: 50%;
    background: var(--bg-plain);
  }

  .empty p {
    margin: 0;
  }

  @media (max-width: 840px) {
    .list-pane {
      border-right: none;
    }

    .list-head {
      gap: 6px;
      padding: 14px 10px 10px 12px;
    }

    .list-scroll {
      padding: 2px 6px 20px;
    }
  }
</style>
