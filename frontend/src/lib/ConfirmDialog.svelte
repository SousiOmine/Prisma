<script lang="ts">
  import Modal from './Modal.svelte';

  interface Props {
    title: string;
    message: string;
    confirmLabel: string;
    busy?: boolean;
    onConfirm: () => void;
    onCancel: () => void;
  }

  let { title, message, confirmLabel, busy = false, onConfirm, onCancel }: Props = $props();
</script>

<Modal {busy} onClose={onCancel} role="alertdialog" labelledby="confirm-title" describedby="confirm-message">
  <h2 id="confirm-title">{title}</h2>
  <p id="confirm-message">{message}</p>
  <div class="actions">
    <button class="ghost" onclick={onCancel} disabled={busy}>キャンセル</button>
    <button class="danger" onclick={onConfirm} disabled={busy}>{busy ? '処理中…' : confirmLabel}</button>
  </div>
</Modal>

<style>
  h2 {
    margin: 0 0 8px;
    font-size: 16px;
    font-weight: 700;
  }

  p {
    margin: 0 0 18px;
    font-size: 13px;
    line-height: 1.7;
    color: var(--text-secondary);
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

  .danger {
    background: var(--accent);
    color: var(--on-accent);
  }

  .danger:hover:not(:disabled) {
    background: var(--accent-hover);
  }

  button:disabled {
    opacity: 0.55;
  }
</style>
