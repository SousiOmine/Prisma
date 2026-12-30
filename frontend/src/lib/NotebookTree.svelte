<script lang="ts">
  import { ContextMenu } from 'bits-ui';
  import { ChevronRight, Folder, FolderPlus, Inbox, NotebookText, Pencil, Plus, Trash2 } from '@lucide/svelte';
  import type { TagInfo } from '../../bindings/github.com/SousiOmine/Prisma/internal/core/models';
  import { untrack } from 'svelte';
  import type { FlatNotebook, ViewKind } from './types';
  import { visibleNotebooks } from './notebooks';
  import ContextMenuContent from './ContextMenuContent.svelte';
  import NotebookNameInput from './NotebookNameInput.svelte';
  import { TRASH_DROP_TARGET, UNFILED_DROP_TARGET } from './memoDrag';

  interface Props {
    activeLibraryId: string;
    notebooks: FlatNotebook[];
    viewKind: ViewKind;
    viewNotebookId: string;
    viewTag: string;
    tags: TagInfo[];
    /** ドラッグ中のメモを受け入れられる行の目印。 */
    dropTarget: string | null;
    onSelect: (kind: ViewKind, notebookId?: string, tag?: string) => void;
    onCreateNotebook: (libraryId: string, parentId: string, name: string) => Promise<boolean>;
    onRenameNotebook: (nb: FlatNotebook) => void;
    onDeleteNotebook: (nb: FlatNotebook) => void;
    /** ノートブックの作成を始めたときに呼ばれる。ライブラリ選択メニューを閉じるのに使う。 */
    onStartCreate?: () => void;
  }

  let {
    activeLibraryId,
    notebooks,
    viewKind,
    viewNotebookId,
    viewTag,
    tags,
    dropTarget,
    onSelect,
    onCreateNotebook,
    onRenameNotebook,
    onDeleteNotebook,
    onStartCreate,
  }: Props = $props();

  // 折りたたんだノートブックの ID を端末に覚えておく。
  const COLLAPSED_KEY = 'prisma.collapsedNotebooks';

  function loadCollapsed(): Record<string, boolean> {
    try {
      const raw = localStorage.getItem(COLLAPSED_KEY);
      const list: unknown = raw ? JSON.parse(raw) : null;
      if (!Array.isArray(list)) return {};
      const out: Record<string, boolean> = {};
      for (const id of list) if (typeof id === 'string') out[id] = true;
      return out;
    } catch {
      return {};
    }
  }

  let collapsed = $state<Record<string, boolean>>(loadCollapsed());
  let creating = $state<{ libraryId: string; parentId: string } | null>(null);

  function saveCollapsed() {
    try {
      const ids = Object.keys(collapsed).filter((id) => collapsed[id]);
      localStorage.setItem(COLLAPSED_KEY, JSON.stringify(ids));
    } catch {
      // 保存できなくても、その場での折りたたみは動く。
    }
  }

  function toggleCollapsed(id: string) {
    if (collapsed[id]) delete collapsed[id];
    else collapsed[id] = true;
    saveCollapsed();
  }

  const hasChildren = $derived.by(() => {
    const ids = new Set<string>();
    for (const nb of notebooks) if (nb.parentId) ids.add(nb.parentId);
    return ids;
  });
  const visible = $derived.by(() => visibleNotebooks(notebooks, collapsed));

  // 表示中のノートブックが折りたたまれた親の下に隠れないよう、親を開く。
  // 自分で折りたためるよう、折りたたみ状態の変化では反応させない。
  $effect(() => {
    const id = viewNotebookId;
    const list = notebooks;
    if (!id) return;
    untrack(() => {
      const byId = new Map(list.map((n) => [n.id, n]));
      let cur = byId.get(id);
      let changed = false;
      while (cur?.parentId) {
        if (collapsed[cur.parentId]) {
          delete collapsed[cur.parentId];
          changed = true;
        }
        cur = byId.get(cur.parentId);
      }
      if (changed) saveCollapsed();
    });
  });

  function startCreate(parentId: string) {
    onStartCreate?.();
    if (parentId && collapsed[parentId]) {
      delete collapsed[parentId];
      saveCollapsed();
    }
    creating = { libraryId: activeLibraryId, parentId };
  }

  function cancel() {
    creating = null;
  }

  const notebookMenu = (nb: FlatNotebook) => [
    { label: '名前を変更', icon: Pencil, onSelect: () => onRenameNotebook(nb) },
    { label: 'サブノートブックを追加', icon: FolderPlus, onSelect: () => startCreate(nb.id) },
    { label: '削除', icon: Trash2, danger: true, separatorBefore: true, onSelect: () => onDeleteNotebook(nb) },
  ];

  function openMenuFromKeyboard(e: KeyboardEvent) {
    if (!(e.key === 'ContextMenu' || (e.shiftKey && e.key === 'F10'))) return;
    const el = e.currentTarget as HTMLElement;
    const rect = el.getBoundingClientRect();
    e.preventDefault();
    el.dispatchEvent(
      new MouseEvent('contextmenu', {
        bubbles: true,
        cancelable: true,
        clientX: rect.left + 12,
        clientY: rect.bottom - 4,
      }),
    );
  }
</script>

<button class="nav-item" class:active={viewKind === 'all'} onclick={() => onSelect('all')}>
  <NotebookText size={16} strokeWidth={1.9} aria-hidden="true" />
  <span class="label">すべてのメモ</span>
</button>

<div class="nb-head">
  <span class="nb-head-title">ノートブック</span>
  <button
    class="nb-head-add"
    title="ノートブックを追加"
    aria-label="ノートブックを追加"
    onclick={() => startCreate('')}
  >
    <Plus size={16} />
  </button>
</div>

{#if creating && creating.libraryId === activeLibraryId && creating.parentId === ''}
  {@render nameInput(creating.libraryId, creating.parentId, 0)}
{/if}

{#each visible as nb (nb.id)}
  <ContextMenu.Root>
    <ContextMenu.Trigger class="ctx-trigger">
      <div class="nb-row" style="--depth:{nb.depth}">
        {#if hasChildren.has(nb.id)}
          <button
            class="nb-toggle"
            aria-label={collapsed[nb.id] ? nb.name + 'を展開する' : nb.name + 'を折りたたむ'}
            aria-expanded={!collapsed[nb.id]}
            data-drop-notebook={nb.id}
            onclick={() => toggleCollapsed(nb.id)}
          >
            <ChevronRight size={16} strokeWidth={1.9} aria-hidden="true" />
          </button>
        {/if}
        <button
          class="nav-item"
          class:active={viewKind === 'notebook' && viewNotebookId === nb.id}
          class:drop-target={dropTarget === nb.id}
          onclick={() => onSelect('notebook', nb.id)}
          onkeydown={openMenuFromKeyboard}
          data-drop-notebook={nb.id}
        >
          <Folder size={16} strokeWidth={1.9} aria-hidden="true" />
          <span class="label">{nb.name}</span>
          {#if nb.memoCount > 0}<span class="count">{nb.memoCount}</span>{/if}
        </button>
      </div>
    </ContextMenu.Trigger>
    <ContextMenuContent items={notebookMenu(nb)} compact />
  </ContextMenu.Root>
  {#if creating && creating.libraryId === activeLibraryId && creating.parentId === nb.id}
    {@render nameInput(creating.libraryId, creating.parentId, nb.depth + 1)}
  {/if}
{/each}

<button
  class="nav-item"
  class:active={viewKind === 'unfiled'}
  class:drop-target={dropTarget === UNFILED_DROP_TARGET}
  onclick={() => onSelect('unfiled')}
  data-drop-notebook=""
>
  <Inbox size={16} strokeWidth={1.9} aria-hidden="true" />
  <span class="label">未分類</span>
</button>
{#if tags.length > 0}
  <div class="nb-head tag-head">
    <span class="nb-head-title">タグ</span>
  </div>
  {#each tags as t (t.name)}
    <button
      class="nav-item tag-nav"
      class:active={viewKind === 'tag' && viewTag === t.name}
      onclick={() => onSelect('tag', '', t.name)}
    >
      <span class="tag-hash" aria-hidden="true">#</span>
      <span class="label">{t.name}</span>
      <span class="count">{t.count}</span>
    </button>
  {/each}
{/if}
<button
  class="nav-item trash-nav"
  class:active={viewKind === 'trash'}
  class:drop-target={dropTarget === TRASH_DROP_TARGET}
  onclick={() => onSelect('trash')}
  data-drop-trash
>
  <Trash2 size={16} strokeWidth={1.9} aria-hidden="true" />
  <span class="label">ごみ箱</span>
</button>

{#snippet nameInput(libraryId: string, parentId: string, depth: number)}
  {#key creating}
    <NotebookNameInput depth={depth} {libraryId} {parentId} {onCreateNotebook} onCancel={cancel} />
  {/key}
{/snippet}

<style>
  .nb-head {
    display: flex;
    align-items: center;
    gap: 4px;
    min-height: 24px;
    margin-top: 16px;
    padding: 0 4px 4px 8px;
  }
  .nb-head-title {
    flex: 1;
    font-size: var(--fs-xs);
    font-weight: 600;
    letter-spacing: 0.04em;
    color: var(--text-tertiary);
  }
  .nb-head-add {
    display: grid;
    place-items: center;
    width: 24px;
    height: 24px;
    border-radius: var(--radius-sm);
    color: var(--text-tertiary);
    transition: background 0.12s ease, color 0.12s ease;
  }
  .nb-head-add:hover {
    background: var(--bg-hover);
    color: var(--text);
  }
  .nav-item {
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
    height: 32px;
    padding: 0 8px 0 calc(8px + var(--depth, 0) * 16px);
    border-radius: var(--radius-sm);
    font-size: var(--fs-sm);
    color: var(--text);
    transition: background 0.12s ease, color 0.12s ease, transform 0.1s ease;
  }
  /* タグはラベル形のアイコンではなく、# を頭に付けたハッシュタグとして並べる。 */
  .tag-nav {
    gap: 0;
  }
  .tag-hash {
    flex-shrink: 0;
    font-size: var(--fs-sm);
    font-weight: 500;
  }
  .nav-item:hover {
    background: var(--bg-hover);
  }
  .nav-item:active {
    transform: scale(0.985);
  }
  .nav-item.active {
    background: var(--bg-active);
    color: var(--accent-ink);
    font-weight: 600;
  }
  .nav-item :global(svg) {
    flex-shrink: 0;
  }
  .label {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .count {
    font-size: var(--fs-xs);
    font-variant-numeric: tabular-nums;
    color: var(--text-tertiary);
    transition: opacity 0.12s ease;
  }
  .nav-item.active .count {
    color: var(--accent-ink);
    opacity: 0.75;
  }
  /* メモをドラッグしているときに、ドロップできる行を強調する。 */
  .nav-item.drop-target,
  .nb-row:hover > .nav-item.drop-target:not(.active) {
    background: var(--accent-soft);
    color: var(--accent-ink);
    box-shadow: inset 0 0 0 1.5px var(--accent);
  }
  .nav-item.drop-target .count {
    color: var(--accent-ink);
    opacity: 0.75;
  }
  .nb-row {
    position: relative;
    display: flex;
    align-items: center;
  }
  .nb-row .nav-item {
    flex: 1;
    min-width: 0;
    padding-left: calc(24px + var(--depth, 0) * 16px);
  }
  .nb-toggle {
    position: absolute;
    top: 50%;
    left: calc(var(--depth, 0) * 16px);
    z-index: 1;
    display: grid;
    place-items: center;
    width: 24px;
    height: 32px;
    border-radius: var(--radius-sm);
    color: var(--text-tertiary);
    transform: translateY(-50%);
    transition: background 0.12s ease, color 0.12s ease;
  }
  .nb-toggle:hover {
    background: var(--bg-hover);
    color: var(--text);
  }
  .nb-toggle :global(svg) {
    transition: transform 0.15s ease;
  }
  .nb-toggle[aria-expanded='true'] :global(svg) {
    transform: rotate(90deg);
  }
  .trash-nav {
    margin-top: 8px;
  }
  .nb-row:hover > .nav-item:not(.active) {
    background: var(--bg-hover);
  }
  @media (pointer: coarse) {
    .nav-item {
      height: var(--tap);
      font-size: var(--fs-md);
    }
    /* 折りたたみ矢印の当たり判定を 48px に広げるぶん、行の字下げもその幅に合わせる。 */
    .nb-row .nav-item {
      padding-left: calc(var(--tap) + var(--depth, 0) * 16px);
    }
    .nb-head-add {
      width: var(--tap);
      height: var(--tap);
    }
    .nb-toggle {
      width: var(--tap);
      height: var(--tap);
    }
  }
</style>
