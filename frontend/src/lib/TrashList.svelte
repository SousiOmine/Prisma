<script lang="ts">
  import { FolderInput, RotateCcw, Trash2 } from '@lucide/svelte';
  import type { TrashEntry } from '../../bindings/github.com/SousiOmine/Prisma/internal/core/models';
  import { formatListDate } from './format';
  import ListPane from './ListPane.svelte';
  import ListRow from './ListRow.svelte';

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

  const menuItems = (entry: TrashEntry) => [
    { label: '元に戻す', icon: RotateCcw, onSelect: () => onRestore(entry.name) },
    { label: '完全に削除', icon: Trash2, danger: true, separatorBefore: true, onSelect: () => onDelete(entry) },
  ];
</script>

<ListPane
  ariaLabel="ごみ箱"
  listLabel="ごみ箱のメモ"
  title="ごみ箱"
  count={entries.length}
  {loading}
  {narrow}
  {onMenu}
  variant="trash"
  showHeadActions={entries.length > 0}
>
  {#snippet headActions()}
    <button class="list-empty-btn" title="ごみ箱を空にする" onclick={onEmpty}>
      <Trash2 size={14} strokeWidth={1.9} aria-hidden="true" />
      <span>空にする</span>
    </button>
  {/snippet}

  {#each entries as e (e.name)}
    <ListRow
      selected={e.name === selectedName}
      title={e.title}
      date={formatListDate(e.deletedAt)}
      snippet={e.snippet}
      placeholder="本文はありません"
      menuItems={menuItems(e)}
      onSelect={() => onSelect(e.name)}
    >
      <span class="list-row-origin">
        <FolderInput size={12} strokeWidth={1.8} aria-hidden="true" />
        <span>{originText(e)}</span>
      </span>
    </ListRow>
  {:else}
    {#if !loading}
      <div class="list-empty">
        <span class="list-empty-icon"><Trash2 size={22} strokeWidth={1.6} /></span>
        <p>ごみ箱は空です</p>
      </div>
    {/if}
  {/each}
</ListPane>
