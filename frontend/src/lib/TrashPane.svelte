<script lang="ts">
  import { onMount } from 'svelte';
  import { Editor } from '@tiptap/core';
  import { ChevronLeft, RotateCcw, Trash2 } from '@lucide/svelte';
  import type { TrashDetail } from '../../bindings/github.com/SousiOmine/Prisma/internal/core/models';
  import { formatFullDate, formatOrigin } from './format';
  import { createEditorExtensions } from './editorExtensions';
  import { openClickedLink } from './editorLinks';
  import './editorShared.css';

  interface Props {
    entry: TrashDetail;
    narrow?: boolean;
    busy?: boolean;
    onRestore: () => void;
    onDelete: () => void;
    onBack?: () => void;
  }

  let { entry, narrow = false, busy = false, onRestore, onDelete, onBack }: Props = $props();

  let editorEl: HTMLDivElement;
  let editor = $state.raw<Editor | null>(null);

  function onEditorClick(e: MouseEvent) {
    void openClickedLink(e, () => {});
  }

  onMount(() => {
    editorEl.addEventListener('click', onEditorClick);
    const e = new Editor({
      element: editorEl,
      editable: false,
      // 読み取り専用。表の列幅変更・セルメニュー・プレースホルダーは付かない。
      extensions: createEditorExtensions(),
      content: entry.bodyHtml || '',
    });
    editor = e;
    return () => {
      editorEl.removeEventListener('click', onEditorClick);
      e.destroy();
    };
  });

  const originText = $derived(formatOrigin(entry.origin ?? ''));
</script>

<main class="trash-pane" aria-label="削除したメモ">
  <header class="ed-head">
    {#if narrow}
      <button class="back-btn" aria-label="一覧に戻る" title="一覧に戻る" onclick={() => onBack?.()}>
        <ChevronLeft size={20} />
      </button>
    {/if}
    <div class="ed-meta">
      <span class="meta-origin">元の場所: {originText}</span>
      <span class="meta-dot" aria-hidden="true">·</span>
      <span>削除: {formatFullDate(entry.deletedAt)}</span>
    </div>
  </header>

  <div class="ed-scroll">
    <div class="ed-inner">
      <h1 class="title-text" class:untitled={!entry.title}>{entry.title || '無題'}</h1>
      <div class="editor-content" bind:this={editorEl}></div>
    </div>
  </div>

  <footer class="trash-actions">
    <button class="danger-btn" onclick={onDelete} disabled={busy}>
      <Trash2 size={16} strokeWidth={1.9} aria-hidden="true" /> 完全に削除
    </button>
    <button class="restore-btn" onclick={onRestore} disabled={busy}>
      <RotateCcw size={16} strokeWidth={1.9} aria-hidden="true" /> {busy ? '処理中…' : '元に戻す'}
    </button>
  </footer>
</main>

<style>
  .trash-pane {
    position: relative;
    display: flex;
    flex-direction: column;
    min-width: 0;
    min-height: 0;
    height: 100%;
    overflow: hidden;
    background: var(--bg);
  }

  /* 共通の .ed-meta に、長い「元の場所」を省略して収める指定を足す。 */
  .ed-meta {
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .meta-origin {
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .trash-actions {
    display: flex;
    flex-shrink: 0;
    justify-content: flex-end;
    gap: 8px;
    padding: 8px 16px;
    border-top: 1px solid var(--border);
    background: var(--bg);
  }

  .trash-actions button {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    height: 32px;
    padding: 0 16px;
    border-radius: var(--radius-md);
    font-size: var(--fs-sm);
    font-weight: 600;
    transition: background 0.12s ease, color 0.12s ease, opacity 0.12s ease;
  }

  .trash-actions button:disabled {
    opacity: 0.55;
  }

  .danger-btn {
    color: var(--text-secondary);
  }

  .danger-btn:hover:not(:disabled) {
    background: var(--bg-hover);
    color: var(--danger-ink);
  }

  .restore-btn {
    background: var(--confirm);
    color: var(--on-accent);
  }

  .restore-btn:hover:not(:disabled) {
    background: var(--confirm-hover);
  }

  @media (max-width: 840px) {
    .trash-actions {
      padding: 8px 12px;
    }

    .trash-actions button {
      flex: 1;
      justify-content: center;
    }
  }

  @media (pointer: coarse) {
    .trash-actions button {
      height: var(--tap);
    }
  }
</style>
