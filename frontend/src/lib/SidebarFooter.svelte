<script lang="ts">
  import { Plus, Settings } from '@lucide/svelte';
  import type { Snippet } from 'svelte';
  import type { LibraryInfo } from '../../bindings/github.com/SousiOmine/Prisma/internal/core/models';
  import LibPicker from './LibPicker.svelte';

  interface Props {
    open?: boolean;
    libraries: LibraryInfo[];
    activeLibraryId: string;
    activeLibName: string;
    onPickLibrary: (libraryId: string) => void;
    onRemoveLibrary: (lib: LibraryInfo) => void;
    onOpenAddLibrary: () => void;
    onOpenSettings: () => void;
    footer?: Snippet;
  }

  let {
    open = $bindable(false),
    libraries,
    activeLibraryId,
    activeLibName,
    onPickLibrary,
    onRemoveLibrary,
    onOpenAddLibrary,
    onOpenSettings,
    footer,
  }: Props = $props();
</script>

<div class="sidebar-foot">
  {@render footer?.()}
  <LibPicker
    bind:open
    {libraries}
    {activeLibraryId}
    {activeLibName}
    onPick={onPickLibrary}
    onRemove={onRemoveLibrary}
  />
  <button class="add-library" onclick={onOpenAddLibrary}>
    <Plus size={16} aria-hidden="true" /> ライブラリを追加
  </button>
  <button class="add-library" onclick={onOpenSettings}>
    <Settings size={16} aria-hidden="true" /> 設定
  </button>
</div>

<style>
  .sidebar-foot {
    display: flex;
    flex-direction: column;
    gap: 4px;
    padding: 8px 12px 16px;
    border-top: 1px solid var(--border);
  }

  .add-library {
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
    height: 32px;
    padding: 0 8px;
    border-radius: var(--radius-sm);
    font-size: var(--fs-sm);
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

  /* タッチ端末では行を高くして押しやすくする。 */
  @media (pointer: coarse) {
    .sidebar-foot {
      gap: 4px;
      padding: 8px 8px 12px;
    }

    .add-library {
      height: var(--tap);
      padding: 0 12px;
      font-size: var(--fs-md);
    }
  }
</style>
