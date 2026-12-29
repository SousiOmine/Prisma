<script lang="ts">
  import { Check, Folder, Inbox } from '@lucide/svelte';
  import Modal from './Modal.svelte';
  import type { FlatNotebook } from './types';

  interface Props {
    memoTitle: string;
    currentNotebookId: string;
    notebooks: FlatNotebook[];
    busy?: boolean;
    onMove: (notebookId: string) => void;
    onCancel: () => void;
  }

  let { memoTitle, currentNotebookId, notebooks, busy = false, onMove, onCancel }: Props = $props();

  let selected = $state<string | null>(null);

  function submit() {
    if (selected !== null) onMove(selected);
  }
</script>

<Modal {busy} onClose={onCancel} labelledby="move-title" describedby="move-message">
  <h2 id="move-title" class="dlg-title">別のノートブックに移動</h2>
  <p id="move-message" class="dlg-text">「{memoTitle || '無題'}」の移動先を選んでください。</p>

  <div class="destinations" role="listbox" aria-label="移動先のノートブック">
    <button
      class="destination"
      class:selected={selected === ''}
      role="option"
      aria-selected={selected === ''}
      disabled={currentNotebookId === '' || busy}
      onclick={() => (selected = '')}
    >
      <Inbox size={16} strokeWidth={1.9} aria-hidden="true" />
      <span class="dest-label">未分類</span>
      {#if currentNotebookId === ''}
        <span class="current">現在</span>
      {:else if selected === ''}
        <Check size={16} strokeWidth={1.9} aria-hidden="true" />
      {/if}
    </button>

    {#each notebooks as nb (nb.id)}
      <button
        class="destination indented"
        class:selected={selected === nb.id}
        style="--depth:{nb.depth}"
        role="option"
        aria-selected={selected === nb.id}
        disabled={currentNotebookId === nb.id || busy}
        onclick={() => (selected = nb.id)}
      >
        <Folder size={16} strokeWidth={1.9} aria-hidden="true" />
        <span class="dest-label">{nb.name}</span>
        {#if currentNotebookId === nb.id}
          <span class="current">現在</span>
        {:else if selected === nb.id}
          <Check size={16} strokeWidth={1.9} aria-hidden="true" />
        {/if}
      </button>
    {/each}
  </div>

  {#if currentNotebookId === '' && notebooks.length === 0}
    <p class="no-destination">移動先のノートブックはまだありません。</p>
  {/if}

  <div class="dialog-actions">
    <button class="btn btn-ghost" onclick={onCancel} disabled={busy}>キャンセル</button>
    <button class="btn btn-primary" onclick={submit} disabled={selected === null || busy}>
      {busy ? '移動中…' : '移動'}
    </button>
  </div>
</Modal>

<style>
  .destinations {
    max-height: min(328px, 48vh);
    margin-bottom: 16px;
    overflow-y: auto;
    padding: 8px;
    border: 1px solid var(--border);
    border-radius: var(--radius-md);
    background: var(--bg-plain);
  }

  .destination {
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
    min-height: 40px;
    padding: 0 8px;
    border-radius: var(--radius-sm);
    font-size: var(--fs-sm);
    color: var(--text);
  }

  .destination.indented {
    padding-left: calc(8px + var(--depth, 0) * 16px);
  }

  .destination:hover:not(:disabled) {
    background: var(--bg-hover);
  }

  .destination.selected {
    background: var(--accent-soft);
    color: var(--accent-ink);
  }

  .destination:disabled {
    color: var(--text-tertiary);
  }

  .destination :global(svg) {
    flex-shrink: 0;
  }

  .dest-label {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .current {
    font-size: var(--fs-xs);
    color: var(--text-tertiary);
  }

  .no-destination {
    margin: 0 0 16px;
    font-size: var(--fs-xs);
    color: var(--text-tertiary);
  }

  @media (pointer: coarse) {
    .destination {
      min-height: var(--tap);
    }
  }
</style>
