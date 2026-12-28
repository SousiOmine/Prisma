<script lang="ts">
  import { ContextMenu } from 'bits-ui';
  import { Check, ChevronDown, ChevronRight, Folder, FolderPlus, Inbox, LibraryBig, NotebookText, Pencil, Plus, Settings, Trash2, X } from '@lucide/svelte';
  import type {
    LibraryInfo,
    State,
    TagInfo,
  } from '../../bindings/github.com/SousiOmine/Prisma/internal/core/models';
  import { untrack, type Snippet } from 'svelte';
  import type { FlatNotebook, ViewKind } from './types';
  import { visibleNotebooks } from './notebooks';
  import ContextMenuContent from './ContextMenuContent.svelte';
  import {
    MEMO_DRAG_MIME,
    TRASH_DROP_TARGET,
    UNFILED_DROP_TARGET,
    canDropMemoOnZone,
    isMemoDragType,
    type DraggingMemo,
  } from './memoDrag';

  interface Props {
    appState: State;
    activeLibraryId: string;
    notebooks: FlatNotebook[];
    viewKind: ViewKind;
    viewNotebookId: string;
    viewTag: string;
    tags: TagInfo[];
    onSelect: (libraryId: string, kind: ViewKind, notebookId?: string, tag?: string) => void;
    onOpenAddLibrary: () => void;
    onRemoveLibrary: (lib: LibraryInfo) => void;
    onCreateNotebook: (libraryId: string, parentId: string, name: string) => Promise<boolean>;
    onRenameNotebook: (nb: FlatNotebook) => void;
    onDeleteNotebook: (nb: FlatNotebook) => void;
    onOpenSettings: () => void;
    /** ドラッグ中のメモ。ノートブックへのドロップ先の判定に使う。 */
    draggingMemo?: DraggingMemo | null;
    onDropMemo?: (memoId: string, targetNotebookId: string) => void;
    /** ごみ箱へドロップしたとき。 */
    onDropTrash?: (memoId: string) => void;
    narrow?: boolean;
    onCloseNav?: () => void;
    footer?: Snippet;
  }

  let {
    appState,
    activeLibraryId,
    notebooks,
    viewKind,
    viewNotebookId,
    viewTag,
    tags,
    onSelect,
    onOpenAddLibrary,
    onRemoveLibrary,
    onCreateNotebook,
    onRenameNotebook,
    onDeleteNotebook,
    onOpenSettings,
    draggingMemo = null,
    onDropMemo,
    onDropTrash,
    narrow = false,
    onCloseNav,
    footer,
  }: Props = $props();

  const libraries = $derived(appState.libraries ?? []);
  const activeLib = $derived(libraries.find((l) => l.id === activeLibraryId) ?? null);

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

  let libPickerOpen = $state(false);
  let libPickerEl = $state<HTMLDivElement | undefined>(undefined);

  // ドラッグ中のメモを受け入れられるノートブック行の目印。未分類は UNFILED_DROP_TARGET。
  let dropTarget = $state<string | null>(null);

  $effect(() => {
    if (!draggingMemo) dropTarget = null;
  });

  let sidebarEl = $state<HTMLElement | undefined>(undefined);

  $effect(() => {
    if (!draggingMemo) return;
    // サイドバーの外へポインタが移ったら強調を消す。
    const onOver = (e: DragEvent) => {
      const target = e.target instanceof Node ? e.target : null;
      if (!target || !sidebarEl?.contains(target)) dropTarget = null;
    };
    window.addEventListener('dragover', onOver, true);
    return () => window.removeEventListener('dragover', onOver, true);
  });

  // ポインタの下にあるドロップ先。ノートブック ID、未分類は空文字、ごみ箱は TRASH_DROP_TARGET。無ければ null。
  function dropZoneOf(event: Event): string | null {
    const raw = event.target;
    const target = raw instanceof Element ? raw : raw instanceof Node ? raw.parentElement : null;
    if (!target) return null;
    if (target.closest('[data-drop-trash]')) return TRASH_DROP_TARGET;
    const row = target.closest('[data-drop-notebook]');
    return row instanceof HTMLElement ? (row.dataset.dropNotebook ?? '') : null;
  }

  function dragOverSidebar(e: DragEvent) {
    if (!draggingMemo) return;
    // WebKit は dragenter を止めないと続く dragover を送ってこない。
    // サイドバーの中では常に受け入れ、有効な行の上だけ強調する。
    e.preventDefault();
    if (e.dataTransfer) e.dataTransfer.dropEffect = 'none';
    const zone = dropZoneOf(e);
    if (zone === null || !canDropMemoOnZone(draggingMemo, zone)) {
      dropTarget = null;
      return;
    }
    if (e.dataTransfer) e.dataTransfer.dropEffect = 'move';
    dropTarget = zone === '' ? UNFILED_DROP_TARGET : zone;
  }

  function dropOnSidebar(e: DragEvent) {
    dropTarget = null;
    const zone = dropZoneOf(e);
    if (zone === null) return;
    if (!isMemoDragType(e.dataTransfer?.types)) return;
    e.preventDefault();
    const fromData = e.dataTransfer?.getData(MEMO_DRAG_MIME) ?? '';
    const memoId = fromData || draggingMemo?.id || '';
    if (!memoId) return;
    if (zone === TRASH_DROP_TARGET) onDropTrash?.(memoId);
    else onDropMemo?.(memoId, zone);
  }

  $effect(() => {
    if (!libPickerOpen) return;
    const onPointer = (e: PointerEvent) => {
      if (libPickerEl && !libPickerEl.contains(e.target as Node)) libPickerOpen = false;
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        libPickerOpen = false;
      }
    };
    window.addEventListener('pointerdown', onPointer, true);
    window.addEventListener('keydown', onKey);
    return () => {
      window.removeEventListener('pointerdown', onPointer, true);
      window.removeEventListener('keydown', onKey);
    };
  });

  function pickLibrary(id: string) {
    libPickerOpen = false;
    if (id !== activeLibraryId) onSelect(id, 'all');
  }

  function selectView(kind: ViewKind, notebookId = '', tag = '') {
    libPickerOpen = false;
    onSelect(activeLibraryId, kind, notebookId, tag);
  }

  function startCreate(parentId: string) {
    libPickerOpen = false;
    if (parentId && collapsed[parentId]) {
      delete collapsed[parentId];
      saveCollapsed();
    }
    beginCreate(activeLibraryId, parentId);
  }

  let creating = $state<{ libraryId: string; parentId: string } | null>(null);
  let newName = $state('');
  let newInput = $state<HTMLInputElement | undefined>(undefined);

  $effect(() => {
    if (creating && newInput) {
      newInput.focus();
    }
  });

  function beginCreate(libraryId: string, parentId: string) {
    creating = { libraryId, parentId };
    newName = '';
  }

  function cancel() {
    creating = null;
    newName = '';
  }

  async function submitNew() {
    const target = creating;
    if (!target) return;
    const name = newName.trim();
    if (!name) return;
    const ok = await onCreateNotebook(target.libraryId, target.parentId, name);
    if (ok) cancel();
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

  function onInputKey(e: KeyboardEvent) {
    if (e.key === 'Enter') {
      e.preventDefault();
      void submitNew();
    } else if (e.key === 'Escape') {
      e.preventDefault();
      cancel();
    }
  }
</script>

<aside
  class="sidebar"
  aria-label="ライブラリとノートブック"
  bind:this={sidebarEl}
  ondragenter={dragOverSidebar}
  ondragover={dragOverSidebar}
  ondrop={dropOnSidebar}
>
  {#if narrow}
    <div class="sidebar-top">
      <button
        class="nav-close"
        aria-label="閉じる"
        onclick={() => {
          libPickerOpen = false;
          onCloseNav?.();
        }}
      >
        <X size={17} />
      </button>
    </div>
  {/if}

  <div class="sidebar-scroll">
    {#if activeLib?.missing}
      <p class="lib-warning">フォルダが見つかりません</p>
    {:else if activeLib}
      <button class="nav-item" class:active={viewKind === 'all'} onclick={() => selectView('all')}>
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
          <Plus size={15} />
        </button>
      </div>

      {#if creating && creating.libraryId === activeLibraryId && creating.parentId === ''}
        {@render nameInput(0)}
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
                  <ChevronRight size={14} strokeWidth={2.1} aria-hidden="true" />
                </button>
              {/if}
              <button
                class="nav-item"
                class:active={viewKind === 'notebook' && viewNotebookId === nb.id}
                class:drop-target={dropTarget === nb.id}
                onclick={() => selectView('notebook', nb.id)}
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
          {@render nameInput(nb.depth + 1)}
        {/if}
      {/each}

      <button
        class="nav-item"
        class:active={viewKind === 'unfiled'}
        class:drop-target={dropTarget === UNFILED_DROP_TARGET}
        onclick={() => selectView('unfiled')}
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
            onclick={() => selectView('tag', '', t.name)}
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
        onclick={() => selectView('trash')}
        data-drop-trash
      >
        <Trash2 size={16} strokeWidth={1.9} aria-hidden="true" />
        <span class="label">ごみ箱</span>
      </button>
    {/if}
  </div>

  <div class="sidebar-foot">
    {@render footer?.()}
    <div class="lib-picker" bind:this={libPickerEl}>
      <button
        class="lib-trigger"
        aria-expanded={libPickerOpen}
        aria-controls="library-picker-list"
        onclick={() => (libPickerOpen = !libPickerOpen)}
      >
        <LibraryBig size={16} strokeWidth={1.9} aria-hidden="true" />
        <span class="lib-trigger-name">{activeLib?.name ?? 'ライブラリ'}</span>
        <ChevronDown size={15} strokeWidth={2.1} aria-hidden="true" />
      </button>
      {#if libPickerOpen}
        <div class="lib-menu" id="library-picker-list">
          {#each libraries as lib (lib.id)}
            <div class="lib-menu-row">
              <button
                class="lib-menu-item"
                aria-current={lib.id === activeLibraryId ? 'true' : undefined}
                onclick={() => pickLibrary(lib.id)}
              >
                <span class="lib-menu-name">{lib.name}</span>
                {#if lib.missing}<span class="lib-menu-missing">フォルダが見つかりません</span>{/if}
                {#if lib.id === activeLibraryId}
                  <Check size={15} strokeWidth={2.4} aria-hidden="true" />
                {/if}
              </button>
              <button
                class="lib-menu-remove"
                title="ライブラリを一覧から外す"
                aria-label={`${lib.name}を一覧から外す`}
                onclick={() => {
                  libPickerOpen = false;
                  onRemoveLibrary(lib);
                }}
              >
                <X size={14} />
              </button>
            </div>
          {/each}
        </div>
      {/if}
    </div>
    <button
      class="add-library"
      onclick={() => {
        libPickerOpen = false;
        onOpenAddLibrary();
      }}
    >
      <Plus size={16} aria-hidden="true" /> ライブラリを追加
    </button>
    <button
      class="add-library"
      onclick={() => {
        libPickerOpen = false;
        onOpenSettings();
      }}
    >
      <Settings size={16} aria-hidden="true" /> 設定
    </button>
  </div>
</aside>

{#snippet nameInput(depth: number)}
  <div class="new-nb" style="--depth:{depth}">
    <Folder size={15} strokeWidth={1.9} aria-hidden="true" />
    <input
      bind:this={newInput}
      bind:value={newName}
      placeholder="ノートブック名"
      aria-label="ノートブック名"
      onkeydown={onInputKey}
    />
  </div>
{/snippet}

<style>
  .sidebar {
    display: flex;
    flex-direction: column;
    height: 100%;
    min-width: 0;
    min-height: 0;
    background: var(--bg-sidebar);
    border-right: 1px solid var(--border);
    user-select: none;
  }

  .sidebar-top {
    display: flex;
    justify-content: flex-end;
    padding: 10px 10px 0;
  }

  .nav-close {
    display: grid;
    place-items: center;
    width: 30px;
    height: 30px;
    border-radius: 50%;
    color: var(--text-tertiary);
    transition: background 0.12s ease, color 0.12s ease, transform 0.1s ease;
  }

  .nav-close:hover {
    background: var(--bg-hover);
    color: var(--text);
  }

  .nav-close:active {
    transform: scale(0.88);
  }

  .lib-picker {
    position: relative;
    margin-bottom: 2px;
  }

  .lib-trigger {
    display: flex;
    align-items: center;
    gap: 6px;
    width: 100%;
    height: 32px;
    padding: 0 8px 0 10px;
    border-radius: 8px;
    color: var(--text);
    font-size: 13.5px;
    font-weight: 400;
    transition: background 0.12s ease, transform 0.1s ease;
  }

  .lib-trigger:hover {
    background: var(--bg-hover);
  }

  .lib-trigger:active {
    transform: scale(0.985);
  }

  .lib-trigger-name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-align: left;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .lib-trigger :global(svg) {
    flex-shrink: 0;
    color: var(--text-tertiary);
  }

  .lib-menu {
    position: absolute;
    bottom: calc(100% + 6px);
    left: 0;
    right: 0;
    z-index: 40;
    max-height: min(320px, 60vh);
    overflow-y: auto;
    padding: 5px;
    border: 1px solid var(--border);
    border-radius: 12px;
    background: var(--bg-sidebar);
    box-shadow: var(--shadow-md);
    transform-origin: bottom center;
    animation: lib-menu-in 0.16s var(--ease-out);
  }

  @keyframes lib-menu-in {
    from {
      opacity: 0;
      transform: translateY(4px) scale(0.97);
    }
    to {
      opacity: 1;
      transform: translateY(0) scale(1);
    }
  }

  .lib-menu-row {
    display: flex;
    align-items: center;
    gap: 2px;
  }

  .lib-menu-item {
    display: flex;
    flex: 1;
    align-items: center;
    gap: 8px;
    min-width: 0;
    padding: 7px 9px;
    border-radius: 8px;
    font-size: 13px;
    text-align: left;
  }

  .lib-menu-item:hover {
    background: var(--bg-hover);
  }

  .lib-menu-item[aria-current='true'] {
    font-weight: 600;
  }

  .lib-menu-item :global(svg) {
    flex-shrink: 0;
    color: var(--accent-ink);
  }

  .lib-menu-name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .lib-menu-missing {
    flex-shrink: 0;
    font-size: 11px;
    font-weight: 400;
    color: var(--text-tertiary);
  }

  .lib-menu-remove {
    display: grid;
    flex-shrink: 0;
    place-items: center;
    width: 28px;
    height: 28px;
    border-radius: 7px;
    color: var(--text-tertiary);
    opacity: 0.6;
    transition: opacity 0.12s ease, background 0.12s ease, color 0.12s ease;
  }

  .lib-menu-remove:hover,
  .lib-menu-remove:focus-visible {
    opacity: 1;
    background: var(--bg-hover);
    color: var(--accent-ink);
  }

  .sidebar-scroll {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    scroll-behavior: smooth;
    overscroll-behavior: contain;
    padding: 12px 10px 16px;
  }

  .lib-warning {
    margin: 8px 10px 6px;
    font-size: 12px;
    color: var(--text-tertiary);
  }

  .nb-head {
    display: flex;
    align-items: center;
    gap: 2px;
    min-height: 26px;
    margin-top: 14px;
    padding: 0 2px 2px 10px;
  }

  .nb-head-title {
    flex: 1;
    font-size: 11.5px;
    font-weight: 600;
    letter-spacing: 0.04em;
    color: var(--text-tertiary);
  }

  .nb-head-add {
    display: grid;
    place-items: center;
    width: 22px;
    height: 22px;
    border-radius: 6px;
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
    padding: 0 10px 0 calc(10px + var(--depth, 0) * 14px);
    border-radius: 8px;
    font-size: 13.5px;
    color: var(--text);
    transition: background 0.12s ease, color 0.12s ease, transform 0.1s ease;
  }

  /* タグはラベル形のアイコンではなく、# を頭に付けたハッシュタグとして並べる。 */
  .tag-nav {
    gap: 0;
  }

  .tag-hash {
    flex-shrink: 0;
    font-size: 14.5px;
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
    font-size: 11px;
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
    padding-left: calc(24px + var(--depth, 0) * 14px);
  }

  .nb-toggle {
    position: absolute;
    top: 50%;
    left: calc(1px + var(--depth, 0) * 14px);
    z-index: 1;
    display: grid;
    place-items: center;
    width: 21px;
    height: 28px;
    border-radius: 6px;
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
    margin-top: 6px;
  }

  .nb-row:hover > .nav-item:not(.active) {
    background: var(--bg-hover);
  }

  .new-nb {
    display: flex;
    align-items: center;
    gap: 8px;
    height: 34px;
    padding: 0 8px 0 calc(24px + var(--depth, 0) * 14px);
  }

  .new-nb :global(svg) {
    flex-shrink: 0;
    color: var(--text-tertiary);
  }

  .new-nb input {
    flex: 1;
    min-width: 0;
    height: 26px;
    padding: 0 8px;
    border: 1px solid var(--accent);
    border-radius: 6px;
    background: var(--bg);
    font-size: 13px;
    outline: none;
  }

  .sidebar-foot {
    display: flex;
    flex-direction: column;
    gap: 2px;
    padding: 10px 12px 14px;
    border-top: 1px solid var(--border);
  }

  .add-library {
    display: flex;
    align-items: center;
    gap: 6px;
    width: 100%;
    height: 32px;
    padding: 0 10px;
    border-radius: 8px;
    font-size: 13px;
    color: var(--text-secondary);
    transition: background 0.12s ease, color 0.12s ease, transform 0.1s ease;
  }

  .add-library:hover {
    background: var(--bg-hover);
    color: var(--text);
  }

  .add-library:active {
    transform: scale(0.98);
  }
</style>
