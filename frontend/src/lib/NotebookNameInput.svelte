<script lang="ts">
  import { Folder } from '@lucide/svelte';

  interface Props {
    depth: number;
    libraryId: string;
    parentId: string;
    onCreateNotebook: (libraryId: string, parentId: string, name: string) => Promise<boolean>;
    onCancel: () => void;
  }

  let { depth, libraryId, parentId, onCreateNotebook, onCancel }: Props = $props();

  let newName = $state('');
  let newInput = $state<HTMLInputElement | undefined>(undefined);

  $effect(() => {
    newInput?.focus();
  });

  async function submitNew() {
    const name = newName.trim();
    if (!name) return;
    const ok = await onCreateNotebook(libraryId, parentId, name);
    if (ok) onCancel();
  }

  function onInputKey(e: KeyboardEvent) {
    if (e.key === 'Enter') {
      e.preventDefault();
      void submitNew();
    } else if (e.key === 'Escape') {
      e.preventDefault();
      onCancel();
    }
  }
</script>

<div class="new-nb" style="--depth:{depth}">
  <Folder size={16} strokeWidth={1.9} aria-hidden="true" />
  <input
    bind:this={newInput}
    bind:value={newName}
    placeholder="ノートブック名"
    aria-label="ノートブック名"
    onkeydown={onInputKey}
  />
</div>

<style>
  .new-nb {
    display: flex;
    align-items: center;
    gap: 8px;
    height: 32px;
    padding: 0 8px 0 calc(24px + var(--depth, 0) * 16px);
  }

  .new-nb :global(svg) {
    flex-shrink: 0;
    color: var(--text-tertiary);
  }

  .new-nb input {
    flex: 1;
    min-width: 0;
    height: 24px;
    padding: 0 8px;
    border: 1px solid var(--accent);
    border-radius: var(--radius-sm);
    background: var(--bg);
    font-size: var(--fs-sm);
    outline: none;
  }

  @media (pointer: coarse) {
    .new-nb {
      height: var(--tap);
      /* ツリーの行は折りたたみ矢印のぶん 48px 字下げするので、入力欄もそろえる。 */
      padding-left: calc(var(--tap) + var(--depth, 0) * 16px);
    }

    .new-nb input {
      height: var(--tap);
    }
  }
</style>
