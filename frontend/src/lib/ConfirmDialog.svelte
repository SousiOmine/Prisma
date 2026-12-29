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
  maxHeight="calc(100dvh - 48px - var(--safe-top) - var(--safe-bottom))"
  overflowY="auto"
  onClose={onCancel}
  role="alertdialog"
  labelledby="confirm-title"
  describedby={details.length ? 'confirm-message confirm-details' : 'confirm-message'}
>
  <h2 id="confirm-title" class="dlg-title">{title}</h2>
  <p id="confirm-message" class="dlg-text">{message}</p>
  {#if details.length}
    <ul id="confirm-details" class="details">
      {#each details as item}
        <li>{item}</li>
      {/each}
    </ul>
  {/if}
  <div class="dialog-actions">
    <button class="btn btn-ghost" onclick={onCancel} disabled={busy}>キャンセル</button>
    <button class="btn btn-danger" onclick={onConfirm} disabled={busy}>{busy ? '処理中…' : confirmLabel}</button>
  </div>
</Modal>

<style>
  .details {
    margin: 0 0 16px;
    padding: 8px 16px 8px 24px;
    max-height: 128px;
    overflow-y: auto;
    border-radius: var(--radius-md);
    background: var(--bg-sidebar);
    font-size: var(--fs-xs);
    line-height: 1.6;
    color: var(--text-secondary);
    overflow-wrap: anywhere;
  }

  .details li {
    white-space: normal;
  }
</style>
