<script lang="ts">
  import { X } from '@lucide/svelte';
  import type {
    LibraryInfo,
    State,
    TagInfo,
  } from '../../bindings/github.com/SousiOmine/Prisma/internal/core/models';
  import type { Snippet } from 'svelte';
  import type { FlatNotebook, ViewKind } from './types';
  import NotebookTree from './NotebookTree.svelte';
  import SidebarFooter from './SidebarFooter.svelte';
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

  let libPickerOpen = $state(false);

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

  function pickLibrary(id: string) {
    libPickerOpen = false;
    if (id !== activeLibraryId) onSelect(id, 'all');
  }

  function selectView(kind: ViewKind, notebookId = '', tag = '') {
    libPickerOpen = false;
    onSelect(activeLibraryId, kind, notebookId, tag);
  }

  function removeLibrary(lib: LibraryInfo) {
    libPickerOpen = false;
    onRemoveLibrary(lib);
  }

  function openAddLibrary() {
    libPickerOpen = false;
    onOpenAddLibrary();
  }

  function openSettings() {
    libPickerOpen = false;
    onOpenSettings();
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
        <X size={16} />
      </button>
    </div>
  {/if}

  <div class="sidebar-scroll">
    {#if activeLib?.missing}
      <p class="lib-warning">フォルダが見つかりません</p>
    {:else if activeLib}
      <NotebookTree
        {activeLibraryId}
        {notebooks}
        {viewKind}
        {viewNotebookId}
        {viewTag}
        {tags}
        {dropTarget}
        onSelect={selectView}
        {onCreateNotebook}
        {onRenameNotebook}
        {onDeleteNotebook}
        onStartCreate={() => (libPickerOpen = false)}
      />
    {/if}
  </div>

  <SidebarFooter
    bind:open={libPickerOpen}
    {libraries}
    {activeLibraryId}
    activeLibName={activeLib?.name ?? 'ライブラリ'}
    onPickLibrary={pickLibrary}
    onRemoveLibrary={removeLibrary}
    onOpenAddLibrary={openAddLibrary}
    onOpenSettings={openSettings}
    {footer}
  />
</aside>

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
    padding: 8px 8px 0;
  }

  .nav-close {
    display: grid;
    place-items: center;
    width: 32px;
    height: 32px;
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

  .sidebar-scroll {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    scroll-behavior: smooth;
    overscroll-behavior: contain;
    padding: 12px 8px 16px;
  }

  .lib-warning {
    margin: 8px 8px 8px;
    font-size: var(--fs-xs);
    color: var(--text-tertiary);
  }

  @media (pointer: coarse) {
    .nav-close {
      width: var(--tap);
      height: var(--tap);
    }
  }
</style>
