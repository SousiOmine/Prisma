<script lang="ts">
  import { onMount } from 'svelte';
  import { Editor } from '@tiptap/core';
  import StarterKit from '@tiptap/starter-kit';
  import { TaskItem, TaskList } from '@tiptap/extension-list';
  import { Image } from '@tiptap/extension-image';
  import { TableKit } from '@tiptap/extension-table';
  import { ChevronLeft, RotateCcw, Trash2 } from '@lucide/svelte';
  import type { TrashDetail } from '../../bindings/github.com/SousiOmine/Prisma/internal/core/models';
  import { formatFullDate } from './format';
  import { BlockIndent } from './indent';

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

  onMount(() => {
    const e = new Editor({
      element: editorEl,
      editable: false,
      extensions: [
        StarterKit.configure({
          heading: { levels: [1, 2, 3] },
          link: { openOnClick: false, autolink: true },
        }),
        BlockIndent,
        TaskList,
        TaskItem.configure({ nested: true }),
        TableKit.configure({ table: { resizable: false } }),
        Image.configure({}),
      ],
      content: entry.bodyHtml || '',
    });
    editor = e;
    return () => {
      e.destroy();
    };
  });

  const originText = $derived(entry.origin ? entry.origin.split('/').join(' / ') : '未分類');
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
      <Trash2 size={15} strokeWidth={1.9} aria-hidden="true" /> 完全に削除
    </button>
    <button class="restore-btn" onclick={onRestore} disabled={busy}>
      <RotateCcw size={15} strokeWidth={2} aria-hidden="true" /> {busy ? '処理中…' : '元に戻す'}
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

  .ed-head {
    display: flex;
    align-items: center;
    gap: 6px;
    height: 46px;
    padding: 0 18px 0 28px;
    flex-shrink: 0;
  }

  .back-btn {
    display: grid;
    place-items: center;
    flex-shrink: 0;
    width: 32px;
    height: 32px;
    margin-left: -10px;
    border-radius: 50%;
    color: var(--text-secondary);
    transition: background 0.12s ease, color 0.12s ease, transform 0.1s ease;
  }

  .back-btn:hover {
    background: var(--bg-hover);
    color: var(--text);
  }

  .back-btn:active {
    transform: scale(0.88);
  }

  .ed-meta {
    display: flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
    overflow: hidden;
    font-size: 12px;
    color: var(--text-tertiary);
    white-space: nowrap;
    text-overflow: ellipsis;
  }

  .meta-origin {
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .meta-dot {
    opacity: 0.6;
  }

  .ed-scroll {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    scroll-behavior: smooth;
    overscroll-behavior: contain;
  }

  .ed-inner {
    max-width: 800px;
    margin: 0 auto;
    padding: 8px 56px 56px;
  }

  .title-text {
    margin: 0 0 4px;
    padding: 4px 0 8px;
    font-size: 28px;
    font-weight: 700;
    line-height: 1.35;
    letter-spacing: -0.02em;
    color: var(--text);
    overflow-wrap: anywhere;
  }

  .title-text.untitled {
    color: var(--text-tertiary);
  }

  .editor-content {
    padding-top: 2px;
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
    gap: 6px;
    height: 34px;
    padding: 0 14px;
    border-radius: 9px;
    font-size: 13px;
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
    color: var(--accent-ink);
  }

  .restore-btn {
    background: var(--accent);
    color: var(--on-accent);
  }

  .restore-btn:hover:not(:disabled) {
    background: var(--accent-hover);
  }

  @media (max-width: 840px) {
    .ed-head {
      height: 42px;
      padding: 0 10px;
    }

    .ed-inner {
      padding: 4px 16px 32px;
    }

    .title-text {
      font-size: 24px;
    }

    .trash-actions {
      padding: 8px 12px;
    }

    .trash-actions button {
      flex: 1;
      justify-content: center;
    }
  }
</style>
