<script lang="ts">
  import { ContextMenu } from 'bits-ui';
  import { Copy, FileText, FolderInput, PanelLeft, Plus, RefreshCw, Search, Trash2, X } from '@lucide/svelte';
  import type { MemoSummary } from '../../bindings/github.com/SousiOmine/Prisma/internal/core/models';
  import { formatListDate } from './format';

  interface Props {
    memos: MemoSummary[];
    selectedId: string;
    heading: string;
    query: string;
    loading: boolean;
    onSelect: (id: string) => void;
    onNew: () => void;
    onQuery: (q: string) => void;
    onRefresh: () => void;
    onDuplicate: (id: string) => void;
    onMove: (id: string) => void;
    onTrash: (id: string) => void;
    narrow?: boolean;
    onMenu?: () => void;
  }

  let {
    memos,
    selectedId,
    heading,
    query,
    loading,
    onSelect,
    onNew,
    onQuery,
    onRefresh,
    onDuplicate,
    onMove,
    onTrash,
    narrow = false,
    onMenu,
  }: Props = $props();

  const emptyMessage = $derived(
    query.trim() ? `「${query.trim()}」に一致するメモがありません` : 'メモはまだありません',
  );
</script>

<section class="list-pane" aria-label="メモ一覧">
  <header class="list-head">
    {#if narrow}
      <button class="icon-btn menu-btn" aria-label="ライブラリとノートブック" title="ライブラリとノートブック" onclick={onMenu}>
        <PanelLeft size={17} />
      </button>
    {/if}
    <div class="head-text">
      <h1 class="list-title">{heading}</h1>
      <p class="list-count">{memos.length}件</p>
    </div>
    <div class="head-actions">
      <button class="icon-btn" title="再読み込み" aria-label="再読み込み" onclick={onRefresh}>
        <RefreshCw size={16} />
      </button>
      <button class="new-btn" title="新しいメモ (Ctrl+N)" aria-label="新しいメモ" onclick={onNew}>
        <Plus size={18} strokeWidth={2.4} />
      </button>
    </div>
  </header>

  <div class="search-field">
    <Search size={15} aria-hidden="true" />
    <input
      type="text"
      placeholder="検索"
      aria-label="メモを検索"
      value={query}
      oninput={(e) => onQuery(e.currentTarget.value)}
    />
    {#if query}
      <button class="clear-btn" aria-label="検索をクリア" onclick={() => onQuery('')}>
        <X size={14} />
      </button>
    {/if}
  </div>

  <div class="list-scroll" role="listbox" aria-label="メモ" aria-busy={loading}>
    {#each memos as m (m.id)}
      <ContextMenu.Root>
        <ContextMenu.Trigger class="note-context-trigger">
          <button
            class="note-row"
            class:selected={m.id === selectedId}
            role="option"
            aria-selected={m.id === selectedId}
            onclick={() => onSelect(m.id)}
            oncontextmenu={() => onSelect(m.id)}
          >
            <span class="row-top">
              <span class="row-title" class:untitled={!m.title}>{m.title || '無題'}</span>
              <span class="row-date">{formatListDate(m.updatedAt)}</span>
            </span>
            <span class="row-snippet">{m.snippet || '本文はまだありません'}</span>
          </button>
        </ContextMenu.Trigger>
        <ContextMenu.Portal>
          <ContextMenu.Content class="note-context-menu" sideOffset={4}>
            <ContextMenu.Item class="note-menu-item" textValue="コピーを作成" onSelect={() => onDuplicate(m.id)}>
              <Copy size={15} strokeWidth={1.9} aria-hidden="true" />
              <span>コピーを作成</span>
            </ContextMenu.Item>
            <ContextMenu.Item class="note-menu-item" textValue="別のノートブックに移動" onSelect={() => onMove(m.id)}>
              <FolderInput size={15} strokeWidth={1.9} aria-hidden="true" />
              <span>別のノートブックに移動</span>
            </ContextMenu.Item>
            <ContextMenu.Separator class="note-menu-separator" />
            <ContextMenu.Item class="note-menu-item danger" textValue="ごみ箱に移動" onSelect={() => onTrash(m.id)}>
              <Trash2 size={15} strokeWidth={1.9} aria-hidden="true" />
              <span>ごみ箱に移動</span>
            </ContextMenu.Item>
          </ContextMenu.Content>
        </ContextMenu.Portal>
      </ContextMenu.Root>
    {:else}
      {#if !loading}
        <div class="empty">
          <span class="empty-icon"><FileText size={22} strokeWidth={1.6} /></span>
          <p>{emptyMessage}</p>
          {#if !query.trim()}
            <p class="empty-hint">「＋」から新しいメモを作成できます</p>
          {/if}
        </div>
      {/if}
    {/each}
  </div>

  <button class="new-fab" title="新しいメモ" aria-label="新しいメモ" onclick={onNew}>
    <Plus size={26} strokeWidth={2.4} />
  </button>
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
    padding: 20px 14px 8px 18px;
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

  .icon-btn,
  .clear-btn {
    transition: background 0.12s ease, color 0.12s ease, transform 0.1s ease;
  }

  .new-btn {
    display: grid;
    place-items: center;
    width: 32px;
    height: 32px;
    border-radius: 50%;
    background: var(--accent);
    color: var(--on-accent);
    box-shadow: 0 1px 3px rgba(0, 0, 0, 0.18);
    transition: background 0.12s ease, transform 0.08s ease;
  }

  .new-btn:hover {
    background: var(--accent-hover);
  }

  .new-btn:active {
    transform: scale(0.95);
  }

  .search-field {
    display: flex;
    align-items: center;
    gap: 6px;
    height: 34px;
    margin: 4px 14px 10px;
    padding: 0 10px;
    border-radius: 9px;
    background: var(--bg-field);
    color: var(--text-tertiary);
    transition: background 0.12s ease, box-shadow 0.12s ease;
  }

  .search-field:focus-within {
    background: var(--bg);
    box-shadow: 0 0 0 1.5px var(--accent);
  }

  .search-field input {
    flex: 1;
    min-width: 0;
    border: none;
    outline: none;
    background: transparent;
    font-size: 13.5px;
    color: var(--text);
  }

  .clear-btn {
    display: grid;
    place-items: center;
    width: 20px;
    height: 20px;
    border-radius: 50%;
    color: var(--text-tertiary);
  }

  .clear-btn:hover {
    background: var(--bg-hover);
    color: var(--text);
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

  :global(.note-context-menu) {
    z-index: 60;
    animation: menu-in 0.16s var(--ease-out);
    min-width: 208px;
    padding: 5px;
    border: 1px solid var(--border);
    border-radius: 12px;
    background: var(--bg);
    box-shadow: var(--shadow-md);
  }

  :global(.note-menu-item) {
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

  :global(.note-menu-item[data-highlighted]) {
    background: var(--bg-hover);
  }

  :global(.note-menu-item.danger) {
    color: var(--accent-ink);
  }

  :global(.note-menu-item svg) {
    flex-shrink: 0;
    opacity: 0.78;
  }

  :global(.note-menu-separator) {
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

  .empty-hint {
    font-size: 12px;
    color: var(--text-tertiary);
    opacity: 0.8;
  }

  @media (max-width: 840px) {
    .list-pane {
      border-right: none;
    }

    .list-head {
      gap: 6px;
      padding: 14px 10px 8px 12px;
    }

    .search-field {
      margin: 4px 10px 10px;
    }

    .list-scroll {
      padding: 2px 6px 20px;
    }
  }

  .new-fab {
    display: none;
  }

  /* 縦画面のスマホ表示では新規メモの＋を押しやすい右下に置く。 */
  @media (max-width: 840px) and (orientation: portrait) {
    .head-actions .new-btn {
      display: none;
    }

    .new-fab {
      position: absolute;
      right: 18px;
      bottom: 20px;
      z-index: 10;
      display: grid;
      place-items: center;
      width: 58px;
      height: 58px;
      border-radius: 50%;
      background: var(--accent);
      color: var(--on-accent);
      box-shadow: 0 6px 18px rgba(0, 0, 0, 0.24);
      transition: background 0.12s ease, transform 0.12s ease;
      animation: fab-in 0.24s var(--ease-out);
    }

    .new-fab:hover {
      background: var(--accent-hover);
    }

    .new-fab:active {
      transform: scale(0.92);
    }

    .list-scroll {
      padding-bottom: 96px;
    }
  }

  @keyframes fab-in {
    from {
      opacity: 0;
      transform: translateY(12px) scale(0.9);
    }
    to {
      opacity: 1;
      transform: translateY(0) scale(1);
    }
  }
</style>
