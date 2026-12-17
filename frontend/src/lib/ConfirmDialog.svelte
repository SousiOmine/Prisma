<script lang="ts">
  interface Props {
    title: string;
    message: string;
    confirmLabel: string;
    busy?: boolean;
    onConfirm: () => void;
    onCancel: () => void;
  }

  let { title, message, confirmLabel, busy = false, onConfirm, onCancel }: Props = $props();

  function onKeydown(e: KeyboardEvent) {
    if (e.key === 'Escape' && !busy) {
      e.preventDefault();
      onCancel();
    }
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
  <div class="dialog" role="alertdialog" aria-modal="true" aria-labelledby="confirm-title" aria-describedby="confirm-message">
    <h2 id="confirm-title">{title}</h2>
    <p id="confirm-message">{message}</p>
    <div class="actions">
      <button class="ghost" onclick={onCancel} disabled={busy}>キャンセル</button>
      <button class="danger" onclick={onConfirm} disabled={busy}>{busy ? '処理中…' : confirmLabel}</button>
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
