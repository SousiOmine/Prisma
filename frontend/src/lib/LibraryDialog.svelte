<script lang="ts">
  import { FolderOpen, Plus, X } from '@lucide/svelte';
  import Modal from './Modal.svelte';
  import { errorMessage } from './format';

  interface Props {
    defaultParent: string;
    onClose: () => void;
    onOpenExisting: () => Promise<void>;
    onCreate: (name: string) => Promise<void>;
    android?: boolean;
  }

  let { defaultParent, onClose, onOpenExisting, onCreate, android = false }: Props = $props();

  let name = $state('デフォルトライブラリ');
  let busy = $state(false);
  let error = $state('');

  async function openExisting() {
    if (busy) return;
    busy = true;
    error = '';
    try {
      await onOpenExisting();
    } catch (err) {
      error = errorMessage(err);
    } finally {
      busy = false;
    }
  }

  async function create(e: SubmitEvent) {
    e.preventDefault();
    const n = name.trim();
    if (!n || busy) return;
    busy = true;
    error = '';
    try {
      await onCreate(n);
    } catch (err) {
      error = errorMessage(err);
    } finally {
      busy = false;
    }
  }
</script>

<Modal
  {busy}
  onClose={onClose}
  labelledby="library-dialog-title"
  zIndex={60}
  width="min(440px, 100%)"
  padding="24px 24px 16px"
>
  <button class="close" aria-label="閉じる" onclick={onClose} disabled={busy}>
    <X size={16} />
  </button>

  <h2 id="library-dialog-title" class="dlg-title">ライブラリを追加</h2>
  <p class="dlg-text">ライブラリは、メモを保存するフォルダです。複数登録できます。</p>

  <section class="block">
    <h3>既存のフォルダから</h3>
    <p class="desc">
      Prismaのライブラリが入ったフォルダ、または新しくライブラリにするフォルダを選びます。{#if android}最初に「すべてのファイルへのアクセス」を許可します。{/if}
    </p>
    <button class="btn btn-outline" onclick={openExisting} disabled={busy}>
      <FolderOpen size={16} strokeWidth={1.9} /> フォルダを開く…
    </button>
  </section>

  <div class="or"><span>または</span></div>

  <form class="block" onsubmit={create}>
    <h3>新しく作る</h3>
    <p class="desc">書類フォルダの Prisma の中にフォルダを作ります。</p>
    <div class="row">
      <input bind:value={name} placeholder="ライブラリ名" aria-label="ライブラリ名" disabled={busy} autocomplete="off" />
      <button class="btn btn-primary" type="submit" disabled={busy || !name.trim()}>
        <Plus size={16} strokeWidth={1.9} /> 作成
      </button>
    </div>
    <p class="hint" title={`${defaultParent}/${name.trim() || '…'}`}>{defaultParent}/{name.trim() || '…'}</p>
  </form>

  {#if error}
    <p class="error" role="alert">{error}</p>
  {/if}
</Modal>

<style>
  .close {
    position: absolute;
    top: 12px;
    right: 12px;
    display: grid;
    place-items: center;
    width: 32px;
    height: 32px;
    border-radius: 50%;
    color: var(--text-tertiary);
  }

  .close:hover {
    background: var(--bg-hover);
    color: var(--text);
  }

  h2 {
    margin: 0 0 8px;
    font-size: var(--fs-lg);
    font-weight: 700;
    letter-spacing: -0.01em;
  }

  h3 {
    margin: 0 0 8px;
    font-size: var(--fs-sm);
    font-weight: 600;
  }

  .desc {
    margin: 0 0 8px;
    font-size: var(--fs-xs);
    line-height: 1.6;
    color: var(--text-secondary);
  }

  .or {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 16px 0;
    font-size: var(--fs-xs);
    color: var(--text-tertiary);
  }

  .or::before,
  .or::after {
    content: '';
    flex: 1;
    height: 1px;
    background: var(--border);
  }

  .row {
    display: flex;
    gap: 8px;
  }

  input {
    flex: 1;
    min-width: 0;
    height: 40px;
    padding: 0 12px;
    border: 1px solid var(--border-strong);
    border-radius: var(--radius-md);
    font-size: var(--fs-sm);
    outline: none;
  }

  input:focus {
    border-color: var(--accent);
    box-shadow: 0 0 0 3px var(--accent-soft);
  }

  .hint {
    overflow: hidden;
    margin: 8px 0 0;
    font-size: var(--fs-xs);
    color: var(--text-tertiary);
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .error {
    margin: 16px 0 0;
    font-size: var(--fs-xs);
    color: var(--danger-ink);
  }

  @media (pointer: coarse) {
    .close {
      width: var(--tap);
      height: var(--tap);
    }

    input {
      height: var(--tap);
    }
  }
</style>
