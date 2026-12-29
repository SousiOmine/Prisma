<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import Modal from './Modal.svelte';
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

<Modal {busy} onClose={onClose} labelledby="rename-notebook-title">
  <form onsubmit={submit}>
    <h2 id="rename-notebook-title" class="dlg-title">ノートブックの名前を変更</h2>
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
    <div class="dialog-actions">
      <button type="button" class="btn btn-ghost" onclick={onClose} disabled={busy}>キャンセル</button>
      <button type="submit" class="btn btn-primary" disabled={busy || !name.trim() || name.trim() === currentName.trim()}>
        {busy ? '変更中…' : '変更'}
      </button>
    </div>
  </form>
</Modal>

<style>
  .field {
    display: flex;
    flex-direction: column;
    gap: 8px;
    margin-bottom: 16px;
    font-size: var(--fs-xs);
    color: var(--text-secondary);
  }

  input {
    height: 40px;
    padding: 0 12px;
    border: 1px solid var(--border-strong);
    border-radius: var(--radius-md);
    background: var(--bg);
    color: var(--text);
    font-size: var(--fs-sm);
    outline: none;
  }

  input:focus {
    border-color: var(--accent);
    box-shadow: 0 0 0 2px var(--accent);
  }

  input:disabled {
    opacity: 0.55;
  }

  .error {
    margin: 0 0 16px;
    font-size: var(--fs-xs);
    line-height: 1.6;
    color: var(--danger-ink);
  }

  @media (pointer: coarse) {
    input {
      height: var(--tap);
    }
  }
</style>
