<script lang="ts">
  import { Copy, FileText, FolderInput, Plus, Search, Trash2, X } from '@lucide/svelte';
  import type { MemoSummary } from '../../bindings/github.com/SousiOmine/Prisma/internal/core/models';
  import { formatListDate } from './format';
  import ListPane from './ListPane.svelte';
  import ListRow from './ListRow.svelte';

  interface Props {
    memos: MemoSummary[];
    selectedId: string;
    heading: string;
    query: string;
    loading: boolean;
    onSelect: (id: string) => void;
    onNew: () => void;
    onQuery: (q: string) => void;
    onDuplicate: (id: string) => void;
    onMove: (id: string) => void;
    onTrash: (id: string) => void;
    /** ドラッグ中のメモの ID。行の薄い表示に使う。 */
    draggingId?: string;
    onDragStart?: (id: string) => void;
    onDragEnd?: () => void;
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
    onDuplicate,
    onMove,
    onTrash,
    draggingId = '',
    onDragStart,
    onDragEnd,
    narrow = false,
    onMenu,
  }: Props = $props();

  const emptyMessage = $derived(
    query.trim() ? `「${query.trim()}」に一致するメモがありません` : 'メモはまだありません',
  );

  const menuItems = (id: string) => [
    { label: 'コピーを作成', icon: Copy, onSelect: () => onDuplicate(id) },
    { label: '別のノートブックに移動', icon: FolderInput, onSelect: () => onMove(id) },
    { label: 'ごみ箱に移動', icon: Trash2, danger: true, separatorBefore: true, onSelect: () => onTrash(id) },
  ];
</script>

<ListPane
  ariaLabel="メモ一覧"
  listLabel="メモ"
  title={heading}
  count={memos.length}
  {loading}
  {narrow}
  {onMenu}
>
  {#snippet headActions()}
    <button class="list-new-btn" title="新しいメモ (Ctrl+N)" aria-label="新しいメモ" onclick={onNew}>
      <Plus size={18} strokeWidth={2.4} />
    </button>
  {/snippet}

  {#snippet toolbar()}
    <div class="list-search">
      <Search size={15} aria-hidden="true" />
      <input
        type="text"
        placeholder="検索"
        aria-label="メモを検索"
        value={query}
        oninput={(e) => onQuery(e.currentTarget.value)}
      />
      {#if query}
        <button class="list-search-clear" aria-label="検索をクリア" onclick={() => onQuery('')}>
          <X size={14} />
        </button>
      {/if}
    </div>
  {/snippet}

  {#each memos as m (m.id)}
    <ListRow
      selected={m.id === selectedId}
      title={m.title}
      date={formatListDate(m.updatedAt)}
      snippet={m.snippet}
      tags={m.tags ?? []}
      placeholder="本文はまだありません"
      menuItems={menuItems(m.id)}
      onSelect={() => onSelect(m.id)}
      dragId={m.id}
      dragging={draggingId === m.id}
      onDragStart={(id) => onDragStart?.(id)}
      onDragEnd={() => onDragEnd?.()}
    />
  {:else}
    {#if !loading}
      <div class="list-empty">
        <span class="list-empty-icon"><FileText size={22} strokeWidth={1.6} /></span>
        <p>{emptyMessage}</p>
        {#if !query.trim()}
          <p class="list-empty-hint">「＋」から新しいメモを作成できます</p>
        {/if}
      </div>
    {/if}
  {/each}

  {#snippet fab()}
    <button class="list-new-fab" title="新しいメモ" aria-label="新しいメモ" onclick={onNew}>
      <Plus size={26} strokeWidth={2.4} />
    </button>
  {/snippet}
</ListPane>
