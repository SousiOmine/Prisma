<script lang="ts">
  import { Check, ChevronDown, Folder, Inbox, LibraryBig, NotebookText, Plus, Settings, Trash2, X } from '@lucide/svelte';
  import type {
    LibraryInfo,
    State,
  } from '../../bindings/github.com/SousiOmine/Prisma/internal/core/models';
  import type { Snippet } from 'svelte';
  import type { FlatNotebook, ViewKind } from './types';

  interface Props {
    appState: State;
    activeLibraryId: string;
    notebooks: FlatNotebook[];
    viewKind: ViewKind;
    viewNotebookId: string;
    onSelect: (libraryId: string, kind: ViewKind, notebookId?: string) => void;
    onOpenAddLibrary: () => void;
    onRemoveLibrary: (lib: LibraryInfo) => void;
    onCreateNotebook: (libraryId: string, parentId: string, name: string) => Promise<boolean>;
    onDeleteNotebook: (nb: FlatNotebook) => void;
    onOpenSettings: () => void;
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
    onSelect,
    onOpenAddLibrary,
    onRemoveLibrary,
    onCreateNotebook,
    onDeleteNotebook,
    onOpenSettings,
    narrow = false,
    onCloseNav,
    footer,
  }: Props = $props();

  const libraries = $derived(appState.libraries ?? []);
  const activeLib = $derived(libraries.find((l) => l.id === activeLibraryId) ?? null);

  let libPickerOpen = $state(false);
  let libPickerEl = $state<HTMLDivElement | undefined>(undefined);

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

  function selectView(kind: ViewKind, notebookId = '') {
    libPickerOpen = false;
    onSelect(activeLibraryId, kind, notebookId);
  }

  function startCreate(parentId: string) {
    libPickerOpen = false;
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

<aside class="sidebar" aria-label="ライブラリとノートブック">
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

      {#each notebooks as nb (nb.id)}
        <div class="nb-row" style="--depth:{nb.depth}">
          <button
            class="nav-item"
            class:active={viewKind === 'notebook' && viewNotebookId === nb.id}
            onclick={() => selectView('notebook', nb.id)}
          >
            <Folder size={16} strokeWidth={1.9} aria-hidden="true" />
            <span class="label">{nb.name}</span>
            {#if nb.memoCount > 0}<span class="count">{nb.memoCount}</span>{/if}
          </button>
          <div class="nb-actions">
            <button
              class="nb-action"
              title="サブノートブックを追加"
              aria-label={`${nb.name}にサブノートブックを追加`}
              onclick={() => startCreate(nb.id)}
            >
              <Plus size={14} />
            </button>
            <button
              class="nb-action nb-del"
              title="ノートブックを削除"
              aria-label={`${nb.name}を削除`}
              onclick={() => onDeleteNotebook(nb)}
            >
              <Trash2 size={14} />
            </button>
          </div>
        </div>
        {#if creating && creating.libraryId === activeLibraryId && creating.parentId === nb.id}
          {@render nameInput(nb.depth + 1)}
        {/if}
      {/each}

      <button class="nav-item" class:active={viewKind === 'unfiled'} onclick={() => selectView('unfiled')}>
        <Inbox size={16} strokeWidth={1.9} aria-hidden="true" />
        <span class="label">未分類</span>
      </button>
      <button class="nav-item trash-nav" class:active={viewKind === 'trash'} onclick={() => selectView('trash')}>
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

  .nb-row {
    position: relative;
    display: flex;
    align-items: center;
  }

  .nb-row .nav-item {
    flex: 1;
    min-width: 0;
    padding-right: 58px;
  }

  .trash-nav {
    margin-top: 6px;
  }

  /* ホバー中は行の上に操作ボタンを重ねて出す。件数はその場で隠す。 */
  .nb-row:hover > .nav-item:not(.active) {
    background: var(--bg-hover);
  }

  .nb-actions {
    position: absolute;
    top: 50%;
    right: 5px;
    display: flex;
    align-items: center;
    gap: 1px;
    opacity: 0;
    pointer-events: none;
    transform: translateY(-50%);
    transition: opacity 0.12s ease;
  }

  .nb-row:hover .nb-actions,
  .nb-row:focus-within .nb-actions {
    opacity: 1;
    pointer-events: auto;
  }

  .nb-action {
    display: grid;
    place-items: center;
    width: 24px;
    height: 24px;
    border-radius: 6px;
    color: var(--text-tertiary);
    transition: background 0.12s ease, color 0.12s ease;
  }

  .nb-action:hover {
    background: var(--bg-hover);
    color: var(--text);
  }

  .nb-del:hover {
    color: var(--accent-ink);
  }

  .nb-row:hover .count,
  .nb-row:focus-within .count {
    opacity: 0;
  }

  @media (hover: none) {
    .nb-actions {
      opacity: 1;
      pointer-events: auto;
    }

    .nb-row .count {
      display: none;
    }
  }

  .new-nb {
    display: flex;
    align-items: center;
    gap: 8px;
    height: 34px;
    padding: 0 8px 0 calc(10px + var(--depth, 0) * 14px);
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
