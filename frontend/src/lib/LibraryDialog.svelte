<script lang="ts">
  import { FolderOpen, Plus, X } from '@lucide/svelte';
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

  function onKeydown(e: KeyboardEvent) {
    if (e.key === 'Escape' && !busy) {
      e.preventDefault();
      onClose();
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
  <div class="dialog" role="dialog" aria-modal="true" aria-labelledby="library-dialog-title">
    <button class="close" aria-label="閉じる" onclick={onClose} disabled={busy}>
      <X size={16} />
    </button>

    <h2 id="library-dialog-title">ライブラリを追加</h2>
    <p class="caption">ライブラリは、メモを保存するフォルダです。複数登録できます。</p>

    <section class="block">
      <h3>既存のフォルダから</h3>
      <p class="desc">
        Prismaのライブラリが入ったフォルダ、または新しくライブラリにするフォルダを選びます。{#if android}最初に「すべてのファイルへのアクセス」を許可します。{/if}
      </p>
      <button class="outline" onclick={openExisting} disabled={busy}>
        <FolderOpen size={16} /> フォルダを開く…
      </button>
    </section>

    <div class="or"><span>または</span></div>

    <form class="block" onsubmit={create}>
      <h3>新しく作る</h3>
      <p class="desc">書類フォルダの Prisma の中にフォルダを作ります。</p>
      <div class="row">
        <input bind:value={name} placeholder="ライブラリ名" aria-label="ライブラリ名" disabled={busy} autocomplete="off" />
        <button class="primary" type="submit" disabled={busy || !name.trim()}>
          <Plus size={15} /> 作成
        </button>
      </div>
      <p class="hint" title={`${defaultParent}/${name.trim() || '…'}`}>{defaultParent}/{name.trim() || '…'}</p>
    </form>

    {#if error}
      <p class="error" role="alert">{error}</p>
    {/if}
  </div>
</div>

<style>
  .overlay {
    animation: overlay-in 0.16s ease-out;
    position: fixed;
    inset: 0;
    z-index: 60;
    display: grid;
    place-items: center;
    padding: 24px;
    background: var(--overlay);
  }

  .dialog {
    animation: dialog-in 0.22s var(--ease-out);
    position: relative;
    width: min(440px, 100%);
    padding: 24px 24px 22px;
    border-radius: 18px;
    background: var(--bg);
    box-shadow: var(--shadow-md);
  }

  .close {
    position: absolute;
    top: 14px;
    right: 14px;
    display: grid;
    place-items: center;
    width: 28px;
    height: 28px;
    border-radius: 50%;
    color: var(--text-tertiary);
  }

  .close:hover {
    background: var(--bg-hover);
    color: var(--text);
  }

  h2 {
    margin: 0 0 6px;
    font-size: 18px;
    font-weight: 700;
    letter-spacing: -0.01em;
  }

  .caption {
    margin: 0 0 18px;
    font-size: 12.5px;
    color: var(--text-secondary);
  }

  h3 {
    margin: 0 0 4px;
    font-size: 13px;
    font-weight: 600;
  }

  .desc {
    margin: 0 0 10px;
    font-size: 12px;
    line-height: 1.6;
    color: var(--text-secondary);
  }

  .outline {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 36px;
    padding: 0 14px;
    border: 1px solid var(--border-strong);
    border-radius: 9px;
    font-size: 13px;
    font-weight: 500;
    transition: background 0.12s ease;
  }

  .outline:hover:not(:disabled) {
    background: var(--bg-plain);
  }

  .outline:disabled {
    opacity: 0.5;
  }

  .or {
    display: flex;
    align-items: center;
    gap: 10px;
    margin: 16px 0;
    font-size: 11.5px;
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
    height: 36px;
    padding: 0 11px;
    border: 1px solid var(--border-strong);
    border-radius: 9px;
    font-size: 13.5px;
    outline: none;
  }

  input:focus {
    border-color: var(--accent);
    box-shadow: 0 0 0 3px var(--accent-soft);
  }

  .primary {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    height: 36px;
    padding: 0 14px;
    border-radius: 9px;
    background: var(--accent);
    color: var(--on-accent);
    font-size: 13px;
    font-weight: 600;
    white-space: nowrap;
  }

  .primary:hover:not(:disabled) {
    background: var(--accent-hover);
  }

  .primary:disabled {
    opacity: 0.5;
  }

  .hint {
    overflow: hidden;
    margin: 6px 0 0;
    font-size: 11px;
    color: var(--text-tertiary);
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .error {
    margin: 14px 0 0;
    font-size: 12.5px;
    color: var(--accent-ink);
  }
</style>
