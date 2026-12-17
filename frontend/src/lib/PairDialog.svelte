<script lang="ts">
  interface Props {
    client: string;
    busy?: boolean;
    onAllow: () => void;
    onDeny: () => void;
  }

  let { client, busy = false, onAllow, onDeny }: Props = $props();

  function onKeydown(e: KeyboardEvent) {
    if (e.key === 'Escape' && !busy) {
      e.preventDefault();
      onDeny();
    }
  }
</script>

<svelte:window onkeydown={onKeydown} />

<div
  class="overlay"
  role="presentation"
  onclick={(e) => {
    if (e.target === e.currentTarget && !busy) onDeny();
  }}
>
  <div class="dialog" role="alertdialog" aria-modal="true" aria-labelledby="pair-title" aria-describedby="pair-message">
    <h2 id="pair-title">ブラウザ拡張を接続</h2>
    <p id="pair-message">
      {client}から接続の要求があります。許可すると、このブラウザで表示中のページをPrismaに保存できるようになります。
    </p>
    <p class="note">心当たりがない場合は「拒否」を選んでください。</p>
    <div class="actions">
      <button class="ghost" onclick={onDeny} disabled={busy}>拒否</button>
      <button class="primary" onclick={onAllow} disabled={busy}>{busy ? '処理中…' : '許可'}</button>
    </div>
  </div>
</div>

<style>
  .overlay {
    animation: overlay-in 0.16s ease-out;
    position: fixed;
    inset: 0;
    z-index: 72;
    display: grid;
    place-items: center;
    padding: 24px;
    background: var(--overlay);
  }

  .dialog {
    animation: dialog-in 0.22s var(--ease-out);
    width: min(420px, 100%);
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
    margin: 0 0 10px;
    font-size: 13px;
    line-height: 1.7;
    color: var(--text-secondary);
  }

  .note {
    margin-bottom: 18px;
    font-size: 12px;
    color: var(--text-tertiary);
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
