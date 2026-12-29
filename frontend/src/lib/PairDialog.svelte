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
  <h2 id="pair-title" class="dlg-title">ブラウザ拡張を接続</h2>
  <p id="pair-message" class="dlg-text">
    {client}から接続の要求があります。許可すると、このブラウザで表示中のページをPrismaに保存できるようになります。
  </p>
  <p class="dlg-note">心当たりがない場合は「拒否」を選んでください。</p>
  <div class="dialog-actions">
    <button class="btn btn-ghost" onclick={onDeny} disabled={busy}>拒否</button>
    <button class="btn btn-primary" onclick={onAllow} disabled={busy}>{busy ? '処理中…' : '許可'}</button>
  </div>
</Modal>
