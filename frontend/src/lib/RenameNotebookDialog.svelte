<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import { errorMessage } from './format';

  interface Props {
    currentName: string;
    onRename: (name: string) => Promise<void>;
    onClose: () => void;
  }

  let { currentName, onRename, onClose }: Props = $props();

  let name = $state(untrack(() => currentName));
  let busy = $state(false);
  let error = $state('');
  let inputEl = $state<HTMLInputElement | undefined>(undefined);

  onMount(() => {
    inputEl?.focus();
    inputEl?.select();
  });

  function onKeydown(e: KeyboardEvent) {
    if (e.key === 'Escape' && !busy) {
      e.preventDefault();
      onClose();
    }
  }

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    const next = name.trim();
    if (!next || busy || next === currentName.trim()) return;
    busy = true;
    error = '';
    try {
      await onRename(next);
    } catch (err) {
      error = errorMessage(err);
    } finally {
      busy = false;
    }
  }
</script>

<svelte:window onkeydown={onKeydown} />

<div
  class="overlay"
  role="presentation"
  onclick={(e) => {
    if (e.target === e.currentTarget && !busy) onClose();
  }}
>
  <div class="dialog" role="dialog" aria-modal="true" aria-labelledby="rename-notebook-title">
    <form onsubmit={submit}>
      <h2 id="rename-notebook-title">ノートブックの名前を変更</h2>
      <label class="field">
        <span>名前</span>
        <input
          bind:this={inputEl}
          bind:value={name}
          maxlength="100"
          autocomplete="off"
          disabled={busy}
        />
      </label>
      {#if error}
        <p class="error" role="alert">{error}</p>
      {/if}
      <div class="actions">
        <button type="button" class="ghost" onclick={onClose} disabled={busy}>キャンセル</button>
        <button type="submit" class="primary" disabled={busy || !name.trim() || name.trim() === currentName.trim()}>
          {busy ? '変更中…' : '変更'}
        </button>
      </div>
    </form>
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
    margin: 0 0 14px;
    font-size: 16px;
    font-weight: 700;
  }

  .field {
    display: flex;
    flex-direction: column;
    gap: 6px;
    margin-bottom: 14px;
    font-size: 12px;
    color: var(--text-secondary);
  }

  input {
    height: 38px;
    padding: 0 11px;
    border: 1px solid var(--border-strong);
    border-radius: 9px;
    background: var(--bg);
    color: var(--text);
    font-size: 14px;
    outline: none;
  }

  input:focus {
    border-color: var(--accent);
    box-shadow: 0 0 0 1.5px var(--accent);
  }

  input:disabled {
    opacity: 0.55;
  }

  .error {
    margin: 0 0 12px;
    font-size: 12px;
    line-height: 1.6;
    color: var(--accent-ink);
  }

  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
  }

  button {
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

  button:disabled {
    opacity: 0.55;
  }
</style>
