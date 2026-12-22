<script lang="ts">
  import Modal from './Modal.svelte';

  interface Props {
    client: string;
    busy?: boolean;
    onAllow: () => void;
    onDeny: () => void;
  }

  let { client, busy = false, onAllow, onDeny }: Props = $props();
</script>

<Modal
  {busy}
  onClose={onDeny}
  role="alertdialog"
  labelledby="pair-title"
  describedby="pair-message"
  zIndex={72}
  width="min(420px, 100%)"
>
  <h2 id="pair-title">ブラウザ拡張を接続</h2>
  <p id="pair-message">
    {client}から接続の要求があります。許可すると、このブラウザで表示中のページをPrismaに保存できるようになります。
  </p>
  <p class="note">心当たりがない場合は「拒否」を選んでください。</p>
  <div class="actions">
    <button class="ghost" onclick={onDeny} disabled={busy}>拒否</button>
    <button class="primary" onclick={onAllow} disabled={busy}>{busy ? '処理中…' : '許可'}</button>
  </div>
</Modal>

<style>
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
