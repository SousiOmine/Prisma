<script lang="ts">
  import Modal from './Modal.svelte';

  interface Props {
    title: string;
    message: string;
    details?: string[];
    confirmLabel: string;
    busy?: boolean;
    onConfirm: () => void;
    onCancel: () => void;
  }

  let { title, message, details = [], confirmLabel, busy = false, onConfirm, onCancel }: Props = $props();
</script>

<Modal
  {busy}
  maxHeight="calc(100dvh - 48px)"
  overflowY="auto"
  onClose={onCancel}
  role="alertdialog"
  labelledby="confirm-title"
  describedby={details.length ? 'confirm-message confirm-details' : 'confirm-message'}
>
  <h2 id="confirm-title">{title}</h2>
  <p id="confirm-message">{message}</p>
  {#if details.length}
    <ul id="confirm-details" class="details">
      {#each details as item}
        <li>{item}</li>
      {/each}
    </ul>
  {/if}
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
    white-space: pre-line;
    overflow-wrap: anywhere;
  }

  .details {
    margin: -6px 0 18px;
    padding: 8px 12px 8px 26px;
    max-height: 132px;
    overflow-y: auto;
    border-radius: 10px;
    background: var(--bg-sidebar);
    font-size: 12px;
    line-height: 1.6;
    color: var(--text-secondary);
    overflow-wrap: anywhere;
  }

  .details li {
    white-space: normal;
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
