<script lang="ts">
  import { Check, Folder, Inbox } from '@lucide/svelte';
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

  function onKeydown(e: KeyboardEvent) {
    if (e.key === 'Escape' && !busy) {
      e.preventDefault();
      onCancel();
    }
  }

  function submit() {
    if (selected !== null) onMove(selected);
  }
</script>

<svelte:window onkeydown={onKeydown} />

<div
  class="overlay"
  role="presentation"
  onclick={(e) => {
    if (e.target === e.currentTarget && !busy) onCancel();
  }}
>
  <div class="dialog" role="dialog" aria-modal="true" aria-labelledby="move-title" aria-describedby="move-message">
    <h2 id="move-title">別のノートブックに移動</h2>
    <p id="move-message">「{memoTitle || '無題'}」の移動先を選んでください。</p>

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
          <Check size={15} aria-hidden="true" />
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
            <Check size={15} aria-hidden="true" />
          {/if}
        </button>
      {/each}
    </div>

    {#if currentNotebookId === '' && notebooks.length === 0}
      <p class="no-destination">移動先のノートブックはまだありません。</p>
    {/if}

    <div class="actions">
      <button class="ghost" onclick={onCancel} disabled={busy}>キャンセル</button>
      <button class="primary" onclick={submit} disabled={selected === null || busy}>
        {busy ? '移動中…' : '移動'}
      </button>
    </div>
  </div>
</div>

<style>
  .overlay {
    animation: overlay-in 0.16s ease-out;
    position: fixed;
    inset: 0;
    z-index: 70;
    display: grid;
    place-items: center;
    padding: 24px;
    background: var(--overlay);
  }

  .dialog {
    animation: dialog-in 0.22s var(--ease-out);
    width: min(400px, 100%);
    padding: 22px 22px 18px;
    border-radius: 18px;
    background: var(--bg);
    box-shadow: var(--shadow-md);
  }

  h2 {
    margin: 0 0 8px;
    font-size: 16px;
    font-weight: 700;
  }

  p {
    margin: 0 0 14px;
    font-size: 13px;
    line-height: 1.7;
    color: var(--text-secondary);
  }

  .destinations {
    max-height: min(330px, 48vh);
    margin-bottom: 16px;
    overflow-y: auto;
    padding: 4px;
    border: 1px solid var(--border);
    border-radius: 12px;
    background: var(--bg-plain);
  }

  .destination {
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
    height: 34px;
    padding: 0 9px;
    border-radius: 8px;
    font-size: 13px;
    color: var(--text);
  }

  .destination.indented {
    padding-left: calc(9px + var(--depth, 0) * 16px);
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
    font-size: 11px;
    color: var(--text-tertiary);
  }

  .no-destination {
    margin: -6px 0 14px;
    font-size: 12px;
    color: var(--text-tertiary);
  }

  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
  }

  .actions button {
    height: 34px;
    padding: 0 14px;
    border-radius: 9px;
    font-size: 13px;
    font-weight: 600;
  }

  .ghost {
    color: var(--text-secondary);
  }

  .ghost:hover:not(:disabled) {
    background: var(--bg-hover);
    color: var(--text);
  }

  .primary {
    background: var(--accent);
    color: var(--on-accent);
  }

  .primary:hover:not(:disabled) {
    background: var(--accent-hover);
  }

  .actions button:disabled {
    opacity: 0.55;
  }
</style>
