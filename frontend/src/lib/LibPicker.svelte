<script lang="ts">
  import { Check, ChevronDown, LibraryBig, X } from '@lucide/svelte';
  import type { LibraryInfo } from '../../bindings/github.com/SousiOmine/Prisma/internal/core/models';

  interface Props {
    /** メニューを開いているか。親からも閉じられるよう bind で受ける。 */
    open?: boolean;
    libraries: LibraryInfo[];
    activeLibraryId: string;
    activeLibName: string;
    onPick: (libraryId: string) => void;
    onRemove: (lib: LibraryInfo) => void;
  }

  let {
    open = $bindable(false),
    libraries,
    activeLibraryId,
    activeLibName,
    onPick,
    onRemove,
  }: Props = $props();

  let libPickerEl = $state<HTMLDivElement | undefined>(undefined);

  $effect(() => {
    if (!open) return;
    const onPointer = (e: PointerEvent) => {
      if (libPickerEl && !libPickerEl.contains(e.target as Node)) open = false;
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && !e.defaultPrevented) {
        e.preventDefault();
        open = false;
      }
    };
    window.addEventListener('pointerdown', onPointer, true);
    window.addEventListener('keydown', onKey);
    return () => {
      window.removeEventListener('pointerdown', onPointer, true);
      window.removeEventListener('keydown', onKey);
    };
  });
</script>

<div class="lib-picker" bind:this={libPickerEl}>
  <button
    class="lib-trigger"
    aria-expanded={open}
    aria-controls="library-picker-list"
    onclick={() => (open = !open)}
  >
    <LibraryBig size={16} strokeWidth={1.9} aria-hidden="true" />
    <span class="lib-trigger-name">{activeLibName}</span>
    <ChevronDown size={16} strokeWidth={1.9} aria-hidden="true" />
  </button>
  {#if open}
    <div class="lib-menu" id="library-picker-list">
      {#each libraries as lib (lib.id)}
        <div class="lib-menu-row">
          <button
            class="lib-menu-item"
            aria-current={lib.id === activeLibraryId ? 'true' : undefined}
            onclick={() => {
              open = false;
              onPick(lib.id);
            }}
          >
            <span class="lib-menu-name">{lib.name}</span>
            {#if lib.missing}<span class="lib-menu-missing">フォルダが見つかりません</span>{/if}
            {#if lib.id === activeLibraryId}
              <Check size={16} strokeWidth={1.9} aria-hidden="true" />
            {/if}
          </button>
          <button
            class="lib-menu-remove"
            title="ライブラリを一覧から外す"
            aria-label={`${lib.name}を一覧から外す`}
            onclick={() => {
              open = false;
              onRemove(lib);
            }}
          >
            <X size={16} />
          </button>
        </div>
      {/each}
    </div>
  {/if}
</div>

<style>
  .lib-picker {
    position: relative;
    margin-bottom: 4px;
  }

  .lib-trigger {
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
    height: 32px;
    padding: 0 8px 0 8px;
    border-radius: var(--radius-sm);
    color: var(--text);
    font-size: var(--fs-sm);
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
    bottom: calc(100% + 8px);
    left: 0;
    right: 0;
    z-index: 40;
    max-height: min(320px, 60vh);
    overflow-y: auto;
    padding: 8px;
    border: 1px solid var(--border);
    border-radius: var(--radius-md);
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
    gap: 4px;
  }

  .lib-menu-item {
    display: flex;
    flex: 1;
    align-items: center;
    gap: 8px;
    min-width: 0;
    padding: 8px 8px;
    border-radius: var(--radius-sm);
    font-size: var(--fs-sm);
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
    font-size: var(--fs-xs);
    font-weight: 400;
    color: var(--text-tertiary);
  }

  .lib-menu-remove {
    display: grid;
    flex-shrink: 0;
    place-items: center;
    width: 32px;
    height: 32px;
    border-radius: var(--radius-sm);
    color: var(--text-tertiary);
    opacity: 0.8;
    transition: opacity 0.12s ease, background 0.12s ease, color 0.12s ease;
  }

  .lib-menu-remove:hover,
  .lib-menu-remove:focus-visible {
    opacity: 1;
    background: var(--bg-hover);
    color: var(--danger-ink);
  }

  /* タッチ操作では、行と削除ボタンを指で押せる大きさにする。 */
  @media (pointer: coarse) {
    .lib-trigger {
      height: var(--tap);
      font-size: var(--fs-md);
    }

    .lib-menu-item {
      min-height: var(--tap);
    }

    .lib-menu-remove {
      width: var(--tap);
      height: var(--tap);
    }
  }
</style>
