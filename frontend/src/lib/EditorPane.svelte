<script lang="ts">
  import { onMount } from 'svelte';
  import { Editor } from '@tiptap/core';
  import StarterKit from '@tiptap/starter-kit';
  import { TaskItem, TaskList } from '@tiptap/extension-list';
  import { Placeholder } from '@tiptap/extensions';
  import {
    Bold,
    Code,
    Heading2,
    Italic,
    List,
    ListOrdered,
    ListTodo,
    Minus,
    Redo2,
    SquareCode,
    Strikethrough,
    TextQuote,
    Trash2,
    Underline,
    Undo2,
  } from '@lucide/svelte';
  import { AppService } from '../../bindings/github.com/SousiOmine/Prisma';
  import type { MemoDetail } from '../../bindings/github.com/SousiOmine/Prisma/internal/core/models';
  import { errorMessage, formatFullDate } from './format';

  interface Props {
    memo: MemoDetail;
    libraryId: string;
    focusTitleToken?: number;
    onSaved: (d: MemoDetail) => void;
    onTrash: (id: string) => void;
    onError: (msg: string) => void;
  }

  let { memo, libraryId, focusTitleToken = 0, onSaved, onTrash, onError }: Props = $props();

  const isMac = /Mac|iPhone|iPad/.test(navigator.platform);
  const mod = isMac ? '⌘' : 'Ctrl+';

  let title = $state('');
  let updatedAt = $state('');
  let titleEl = $state<HTMLInputElement | undefined>(undefined);
  let editorEl: HTMLDivElement;
  let editor = $state.raw<Editor | null>(null);
  let saveState = $state<'idle' | 'saving' | 'saved' | 'error'>('idle');
  let confirmingTrash = $state(false);

  let marks = $state({
    bold: false,
    italic: false,
    underline: false,
    strike: false,
    h2: false,
    bullet: false,
    ordered: false,
    task: false,
    quote: false,
    code: false,
    codeBlock: false,
    canUndo: false,
    canRedo: false,
  });

  const saveText = $derived(
    saveState === 'saving'
      ? '保存中…'
      : saveState === 'saved'
        ? '保存しました'
        : saveState === 'error'
          ? '保存できませんでした'
          : '',
  );

  let currentId = '';
  let dirty = false;
  let applying = false;
  let saveTimer: ReturnType<typeof setTimeout> | undefined;
  let loadToken = 0;

  onMount(() => {
    const e = new Editor({
      element: editorEl,
      extensions: [
        StarterKit.configure({
          heading: { levels: [1, 2, 3] },
          link: { openOnClick: false, autolink: true },
        }),
        TaskList,
        TaskItem.configure({ nested: true }),
        Placeholder.configure({ placeholder: 'ここに書き留める…' }),
      ],
      content: memo.bodyHtml || '',
      onUpdate: () => {
        if (!applying) markDirty();
      },
      onTransaction: () => refreshToolbar(),
      onFocus: () => {
        confirmingTrash = false;
      },
    });
    editor = e;
    currentId = memo.id;
    title = memo.title ?? '';
    updatedAt = memo.updatedAt;
    refreshToolbar();

    return () => {
      clearTimeout(saveTimer);
      void flushSave();
      e.destroy();
      editor = null;
    };
  });

  // Load another memo into the same editor instance.
  $effect(() => {
    const m = memo;
    const e = editor;
    if (!e || !m || m.id === currentId) return;
    const token = ++loadToken;
    void (async () => {
      await flushSave();
      if (token !== loadToken) return;
      const cur = editor;
      if (!cur) return;
      currentId = m.id;
      title = m.title ?? '';
      updatedAt = m.updatedAt;
      saveState = 'idle';
      dirty = false;
      confirmingTrash = false;
      applying = true;
      cur.commands.setContent(m.bodyHtml || '', { emitUpdate: false });
      applying = false;
      refreshToolbar();
    })();
  });

  // Focus the title after "new memo".
  $effect(() => {
    if (focusTitleToken > 0 && titleEl) {
      titleEl.focus();
    }
  });

  function markDirty() {
    dirty = true;
    saveState = 'saving';
    clearTimeout(saveTimer);
    saveTimer = setTimeout(() => {
      void flushSave();
    }, 700);
  }

  async function flushSave(): Promise<void> {
    clearTimeout(saveTimer);
    saveTimer = undefined;
    if (!dirty || !editor) return;
    const id = currentId;
    const t = title;
    const html = editor.getHTML();
    dirty = false;
    saveState = 'saving';
    try {
      const saved = await AppService.SaveMemo(libraryId, id, t, html);
      if (saved && currentId === id) {
        updatedAt = saved.updatedAt;
        if (!dirty) saveState = 'saved';
        onSaved(saved);
      }
    } catch (err) {
      dirty = true;
      saveState = 'error';
      onError(errorMessage(err));
    }
  }

  function refreshToolbar() {
    const e = editor;
    if (!e) return;
    marks.bold = e.isActive('bold');
    marks.italic = e.isActive('italic');
    marks.underline = e.isActive('underline');
    marks.strike = e.isActive('strike');
    marks.h2 = e.isActive('heading', { level: 2 });
    marks.bullet = e.isActive('bulletList');
    marks.ordered = e.isActive('orderedList');
    marks.task = e.isActive('taskList');
    marks.quote = e.isActive('blockquote');
    marks.code = e.isActive('code');
    marks.codeBlock = e.isActive('codeBlock');
    marks.canUndo = e.can().undo();
    marks.canRedo = e.can().redo();
  }

  function onTitleKey(e: KeyboardEvent) {
    if (e.key === 'Enter') {
      e.preventDefault();
      editor?.commands.focus('start');
    }
  }

  /** Flush pending edits to disk right now (called before switching memos/views). */
  export function flush(): Promise<void> {
    return flushSave();
  }

  function doTrash() {
    clearTimeout(saveTimer);
    dirty = false;
    confirmingTrash = false;
    onTrash(memo.id);
  }
</script>

<main class="editor-pane" aria-label="エディタ">
  <header class="ed-head">
    <div class="ed-meta">
      <span class="meta-date">{formatFullDate(updatedAt)}</span>
      {#if saveText}
        <span class="meta-dot" aria-hidden="true">·</span>
        <span class="meta-save" class:error={saveState === 'error'} aria-live="polite">{saveText}</span>
      {/if}
    </div>
    <div class="ed-actions">
      <button
        class="icon-btn"
        class:on={confirmingTrash}
        title="メモを削除"
        aria-label="メモを削除"
        onclick={() => (confirmingTrash = !confirmingTrash)}
      >
        <Trash2 size={17} />
      </button>
    </div>
  </header>

  {#if confirmingTrash}
    <div class="confirm-pop" role="alertdialog" aria-label="メモを削除">
      <p>このメモをゴミ箱に移動しますか？</p>
      <div class="confirm-actions">
        <button class="btn ghost" onclick={() => (confirmingTrash = false)}>キャンセル</button>
        <button class="btn danger" onclick={doTrash}>削除</button>
      </div>
    </div>
  {/if}

  <div class="ed-scroll">
    <div class="ed-inner">
      <input
        bind:this={titleEl}
        class="title-input"
        type="text"
        placeholder="無題"
        aria-label="タイトル"
        bind:value={title}
        oninput={markDirty}
        onkeydown={onTitleKey}
      />

      <div class="toolbar" role="toolbar" aria-label="書式">
        <button class="tool-btn" title={`元に戻す (${mod}Z)`} aria-label="元に戻す" disabled={!marks.canUndo}
          onclick={() => editor?.chain().focus().undo().run()}>
          <Undo2 size={17} />
        </button>
        <button class="tool-btn" title={`やり直す (${mod}Shift+Z)`} aria-label="やり直す" disabled={!marks.canRedo}
          onclick={() => editor?.chain().focus().redo().run()}>
          <Redo2 size={17} />
        </button>
        <span class="tool-sep" aria-hidden="true"></span>
        <button class="tool-btn" class:is-active={marks.bold} title={`太字 (${mod}B)`} aria-label="太字" aria-pressed={marks.bold}
          onclick={() => editor?.chain().focus().toggleBold().run()}>
          <Bold size={17} />
        </button>
        <button class="tool-btn" class:is-active={marks.italic} title={`斜体 (${mod}I)`} aria-label="斜体" aria-pressed={marks.italic}
          onclick={() => editor?.chain().focus().toggleItalic().run()}>
          <Italic size={17} />
        </button>
        <button class="tool-btn" class:is-active={marks.underline} title={`下線 (${mod}U)`} aria-label="下線" aria-pressed={marks.underline}
          onclick={() => editor?.chain().focus().toggleUnderline().run()}>
          <Underline size={17} />
        </button>
        <button class="tool-btn" class:is-active={marks.strike} title="取り消し線" aria-label="取り消し線" aria-pressed={marks.strike}
          onclick={() => editor?.chain().focus().toggleStrike().run()}>
          <Strikethrough size={17} />
        </button>
        <button class="tool-btn" class:is-active={marks.code} title="インラインコード" aria-label="インラインコード" aria-pressed={marks.code}
          onclick={() => editor?.chain().focus().toggleCode().run()}>
          <Code size={17} />
        </button>
        <span class="tool-sep" aria-hidden="true"></span>
        <button class="tool-btn" class:is-active={marks.h2} title="見出し" aria-label="見出し" aria-pressed={marks.h2}
          onclick={() => editor?.chain().focus().toggleHeading({ level: 2 }).run()}>
          <Heading2 size={17} />
        </button>
        <button class="tool-btn" class:is-active={marks.bullet} title="箇条書き" aria-label="箇条書き" aria-pressed={marks.bullet}
          onclick={() => editor?.chain().focus().toggleBulletList().run()}>
          <List size={17} />
        </button>
        <button class="tool-btn" class:is-active={marks.ordered} title="番号付きリスト" aria-label="番号付きリスト" aria-pressed={marks.ordered}
          onclick={() => editor?.chain().focus().toggleOrderedList().run()}>
          <ListOrdered size={17} />
        </button>
        <button class="tool-btn" class:is-active={marks.task} title="チェックリスト" aria-label="チェックリスト" aria-pressed={marks.task}
          onclick={() => editor?.chain().focus().toggleTaskList().run()}>
          <ListTodo size={17} />
        </button>
        <button class="tool-btn" class:is-active={marks.quote} title="引用" aria-label="引用" aria-pressed={marks.quote}
          onclick={() => editor?.chain().focus().toggleBlockquote().run()}>
          <TextQuote size={17} />
        </button>
        <button class="tool-btn" class:is-active={marks.codeBlock} title="コードブロック" aria-label="コードブロック" aria-pressed={marks.codeBlock}
          onclick={() => editor?.chain().focus().toggleCodeBlock().run()}>
          <SquareCode size={17} />
        </button>
        <button class="tool-btn" title="区切り線" aria-label="区切り線"
          onclick={() => editor?.chain().focus().setHorizontalRule().run()}>
          <Minus size={17} />
        </button>
      </div>

      <div class="editor-content" bind:this={editorEl}></div>
    </div>
  </div>
</main>

<style>
  .editor-pane {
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
    justify-content: space-between;
    gap: 12px;
    height: 46px;
    padding: 0 18px 0 28px;
    flex-shrink: 0;
  }

  .ed-meta {
    display: flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
    font-size: 12px;
    color: var(--text-tertiary);
    white-space: nowrap;
  }

  .meta-save.error {
    color: var(--accent-ink);
  }

  .meta-dot {
    opacity: 0.6;
  }

  .icon-btn {
    display: grid;
    place-items: center;
    width: 30px;
    height: 30px;
    border-radius: 50%;
    color: var(--text-tertiary);
    transition: background 0.12s ease, color 0.12s ease;
  }

  .icon-btn:hover,
  .icon-btn.on {
    background: var(--bg-hover);
    color: var(--accent-ink);
  }

  .confirm-pop {
    position: absolute;
    top: 46px;
    right: 16px;
    z-index: 20;
    width: 250px;
    padding: 14px 14px 12px;
    border: 1px solid var(--border);
    border-radius: var(--radius-lg);
    background: var(--bg);
    box-shadow: var(--shadow-md);
  }

  .confirm-pop p {
    margin: 0 0 12px;
    font-size: 13px;
    line-height: 1.6;
  }

  .confirm-actions {
    display: flex;
    justify-content: flex-end;
    gap: 6px;
  }

  .btn {
    height: 28px;
    padding: 0 12px;
    border-radius: 7px;
    font-size: 12.5px;
    font-weight: 600;
  }

  .btn.ghost {
    color: var(--text-secondary);
  }

  .btn.ghost:hover {
    background: var(--bg-hover);
    color: var(--text);
  }

  .btn.danger {
    background: var(--accent);
    color: #fff;
  }

  .btn.danger:hover {
    background: var(--accent-hover);
  }

  .ed-scroll {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
  }

  .ed-inner {
    max-width: 800px;
    margin: 0 auto;
    padding: 8px 56px 140px;
  }

  .title-input {
    display: block;
    width: 100%;
    margin: 0 0 4px;
    padding: 4px 0 8px;
    border: none;
    outline: none;
    background: transparent;
    font-family: inherit;
    font-size: 28px;
    font-weight: 700;
    line-height: 1.35;
    letter-spacing: -0.02em;
    color: var(--text);
  }

  .title-input::placeholder {
    color: var(--text-tertiary);
    opacity: 0.75;
  }

  .toolbar {
    position: sticky;
    top: 0;
    z-index: 3;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 1px;
    margin: 0 -6px 8px;
    padding: 5px 6px;
    border-radius: 10px;
    background: rgba(255, 255, 255, 0.93);
    backdrop-filter: blur(8px);
  }

  .tool-btn {
    display: grid;
    place-items: center;
    width: 30px;
    height: 30px;
    border-radius: 7px;
    color: var(--text-secondary);
    transition: background 0.1s ease, color 0.1s ease;
  }

  .tool-btn:hover:not(:disabled) {
    background: var(--bg-hover);
    color: var(--text);
  }

  .tool-btn.is-active {
    background: var(--accent-soft);
    color: var(--accent-ink);
  }

  .tool-btn:disabled {
    opacity: 0.35;
  }

  .tool-sep {
    width: 1px;
    height: 18px;
    margin: 0 5px;
    background: var(--border);
  }

  .editor-content {
    padding-top: 2px;
  }
</style>
