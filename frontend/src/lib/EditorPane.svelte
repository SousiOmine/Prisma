<script lang="ts">
  import { onMount } from 'svelte';
  import { Editor } from '@tiptap/core';
  import StarterKit from '@tiptap/starter-kit';
  import { TaskItem, TaskList } from '@tiptap/extension-list';
  import { Image } from '@tiptap/extension-image';
  import { TableKit } from '@tiptap/extension-table';
  import { Placeholder } from '@tiptap/extensions';
  import {
    Bold,
    ChevronLeft,
    Code,
    Heading2,
    IndentDecrease,
    IndentIncrease,
    Italic,
    List,
    ListOrdered,
    ListTodo,
    Minus,
    Redo2,
    SquareCode,
    Strikethrough,
    Table2,
    TextQuote,
    Underline,
    Undo2,
  } from '@lucide/svelte';
  import { AppService } from '../../bindings/github.com/SousiOmine/Prisma';
  import type { MemoDetail } from '../../bindings/github.com/SousiOmine/Prisma/internal/core/models';
  import { errorMessage, formatFullDate } from './format';
  import { BlockIndent, currentBlockIndent } from './indent';
  import { TableCellMenu } from './tableCellMenu';
  import { TableColumnResizeFix } from './tableResize';

  interface Props {
    memo: MemoDetail;
    libraryId: string;
    narrow?: boolean;
    focusTitleToken?: number;
    onSaved: (d: MemoDetail) => void;
    onError: (msg: string) => void;
    onBack?: () => void;
  }

  let { memo, libraryId, narrow = false, focusTitleToken = 0, onSaved, onError, onBack }: Props = $props();

  const isMac = /Mac|iPhone|iPad/.test(navigator.platform);
  const mod = isMac ? '⌘' : 'Ctrl+';

  let title = $state('');
  let updatedAt = $state('');
  let titleEl = $state<HTMLInputElement | undefined>(undefined);
  let editorEl: HTMLDivElement;
  let editor = $state.raw<Editor | null>(null);
  let saveState = $state<'idle' | 'saving' | 'saved' | 'error'>('idle');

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
    table: false,
    canIndent: false,
    canOutdent: false,
    canUndo: false,
    canRedo: false,
  });

  let cellMenu = $state<{ left: number; top: number } | null>(null);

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
  let editorComposing = false;
  let titleComposing = false;
  let saveTimer: ReturnType<typeof setTimeout> | undefined;
  let saving: Promise<void> | null = null;
  let loadToken = 0;

  type FailedSave = { id: string; title: string; html: string };
  // 保存に失敗した内容を覚えておき、間隔を伸ばしながら自動で再試行する。
  const failedSaves = new Map<string, FailedSave>();
  let retryTimer: ReturnType<typeof setTimeout> | undefined;
  let retryRound = 0;
  let lastErrorToastAt = 0;
  let destroyed = false;

  onMount(() => {
    editorEl.addEventListener('click', onEditorClick);
    editorEl.addEventListener('keydown', onEditorKeydown);
    editorEl.addEventListener('keydown', onEditorKeydownCapture, true);
    editorEl.addEventListener('compositionstart', onEditorCompositionStart);
    editorEl.addEventListener('compositionend', onEditorCompositionEnd);
    editorEl.addEventListener('focusout', onEditorFocusOut);
    const e = new Editor({
      element: editorEl,
      extensions: [
        StarterKit.configure({
          heading: { levels: [1, 2, 3] },
          link: { openOnClick: false, autolink: true },
        }),
        BlockIndent,
        TaskList,
        TaskItem.configure({ nested: true }),
        TableKit.configure({ table: { resizable: true } }),
        TableColumnResizeFix,
        Image.configure({}),
        TableCellMenu,
        Placeholder.configure({ placeholder: 'ここに書き留める…' }),
      ],
      content: memo.bodyHtml || '',
      onUpdate: () => {
        if (!applying) markDirty();
      },
      onTransaction: () => {
        if (!editorComposing) refreshToolbar();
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
      destroyed = true;
      clearTimeout(retryTimer);
      failedSaves.clear();
      editorEl.removeEventListener('click', onEditorClick);
      editorEl.removeEventListener('keydown', onEditorKeydown);
      editorEl.removeEventListener('keydown', onEditorKeydownCapture, true);
      editorEl.removeEventListener('compositionstart', onEditorCompositionStart);
      editorEl.removeEventListener('compositionend', onEditorCompositionEnd);
      editorEl.removeEventListener('focusout', onEditorFocusOut);
      editorComposing = false;
      titleComposing = false;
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
      editorComposing = false;
      titleComposing = false;
      currentId = m.id;
      title = m.title ?? '';
      updatedAt = m.updatedAt;
      saveState = 'idle';
      dirty = false;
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
    // 変換中は保存も画面状態の更新も遅らせ、確定後にまとめて行う。
    if (editorComposing || titleComposing) return;
    saveState = 'saving';
    // 新しい編集内容をすぐ保存するので、前の失敗分の再試行は不要になる。
    forgetFailedSave(currentId);
    clearTimeout(saveTimer);
    saveTimer = setTimeout(() => {
      void flushSave();
    }, 700);
  }

  async function flushSave(): Promise<void> {
    clearTimeout(saveTimer);
    saveTimer = undefined;
    // 進行中の保存があれば終わるまで待つ。終了やノートブック削除の前に
    // 呼ばれたとき、保存が終わる前にファイルが動かないようにする。
    while (saving) {
      await saving;
    }
    if (!dirty || !editor) return;
    const id = currentId;
    const t = title;
    const html = editor.getHTML();
    dirty = false;
    saveState = 'saving';
    const run = (async () => {
      try {
        const saved = await AppService.SaveMemo(libraryId, id, t, html);
        if (!saved) return;
        forgetFailedSave(id);
        if (currentId === id) {
          updatedAt = saved.updatedAt;
          if (!dirty) saveState = 'saved';
          onSaved(saved);
        } else {
          onSaved(saved);
        }
      } catch (err) {
        if (currentId === id) dirty = true;
        saveState = 'error';
        rememberFailedSave({ id, title: t, html }, err);
      }
    })();
    saving = run;
    try {
      await run;
    } finally {
      if (saving === run) saving = null;
    }
  }

  function rememberFailedSave(p: FailedSave, err?: unknown) {
    failedSaves.set(p.id, p);
    // 失敗が続く間は、同じ通知を10秒おきに1回だけにする。
    const now = Date.now();
    if (err !== undefined && now - lastErrorToastAt > 10000) {
      lastErrorToastAt = now;
      onError(errorMessage(err));
    }
    if (destroyed) return;
    scheduleRetry();
  }

  function forgetFailedSave(id: string) {
    if (!failedSaves.delete(id)) return;
    if (failedSaves.size === 0) {
      clearTimeout(retryTimer);
      retryTimer = undefined;
      retryRound = 0;
    }
  }

  function scheduleRetry() {
    clearTimeout(retryTimer);
    retryTimer = setTimeout(() => {
      void retryFailedSaves();
    }, Math.min(30000, 1000 * 2 ** retryRound));
    retryRound++;
  }

  async function retryFailedSaves(): Promise<void> {
    const entries = [...failedSaves.values()];
    for (const p of entries) {
      if (failedSaves.get(p.id) !== p) continue;
      try {
        const saved = await AppService.SaveMemo(libraryId, p.id, p.title, p.html);
        // 再試行中に新しい編集が保存を始めていたら、古い内容では上書きしない。
        if (failedSaves.get(p.id) !== p) continue;
        failedSaves.delete(p.id);
        if (!saved) continue;
        if (currentId === p.id) {
          updatedAt = saved.updatedAt;
          if (!dirty && saveState === 'error') saveState = 'saved';
        }
        onSaved(saved);
      } catch {
        // まだ失敗した。通知は出し直さず、次の間隔でもう一度試す。
      }
    }
    if (failedSaves.size === 0) {
      retryRound = 0;
      return;
    }
    if (destroyed) return;
    scheduleRetry();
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
    marks.table = e.isActive('table');
    marks.canIndent = e.can().indentBlock();
    marks.canOutdent = e.can().outdentBlock();
    marks.canUndo = e.can().undo();
    marks.canRedo = e.can().redo();
  }

  function insertTable() {
    editor?.chain().focus().insertTable({ rows: 3, cols: 3, withHeaderRow: true }).run();
  }

  // セルの右端に出る3点ボタンのクリック。カーソルをそのセルへ移してメニューを開く。
  function onEditorClick(e: MouseEvent) {
    const btn = (e.target as HTMLElement | null)?.closest?.('.cell-menu-btn') as HTMLElement | null;
    const ed = editor;
    if (!btn || !ed) return;
    e.preventDefault();
    const cell = btn.closest('td, th');
    if (!cell) return;
    const pos = ed.view.posAtDOM(cell, 0);
    ed.chain().focus().setTextSelection(pos).run();
    const rect = btn.getBoundingClientRect();
    const width = 184;
    const height = 256;
    let left = rect.right - width;
    if (left < 8) left = 8;
    let top = rect.bottom + 4;
    if (top + height > window.innerHeight) top = Math.max(8, rect.top - height - 4);
    cellMenu = { left, top };
  }

  type TableMenuAction =
    | 'rowBefore'
    | 'rowAfter'
    | 'colBefore'
    | 'colAfter'
    | 'rowDelete'
    | 'colDelete'
    | 'tableDelete';

  function runTableAction(action: TableMenuAction) {
    cellMenu = null;
    const ed = editor;
    if (!ed) return;
    switch (action) {
      case 'rowBefore':
        ed.chain().focus().addRowBefore().run();
        break;
      case 'rowAfter':
        ed.chain().focus().addRowAfter().run();
        break;
      case 'colBefore':
        ed.chain().focus().addColumnBefore().run();
        break;
      case 'colAfter':
        ed.chain().focus().addColumnAfter().run();
        break;
      case 'rowDelete':
        ed.chain().focus().deleteRow().run();
        break;
      case 'colDelete':
        ed.chain().focus().deleteColumn().run();
        break;
      case 'tableDelete':
        ed.chain().focus().deleteTable().run();
        break;
    }
  }

  function onWindowKeydown(e: KeyboardEvent) {
    if (e.key === 'Escape' && cellMenu) {
      e.preventDefault();
      cellMenu = null;
    }
  }

  function onTitleKey(e: KeyboardEvent) {
    if (e.isComposing || e.keyCode === 229) return;
    if (e.key === 'Enter') {
      e.preventDefault();
      editor?.commands.focus('start');
    } else if (e.key === 'Tab' && !e.shiftKey && !e.ctrlKey && !e.metaKey && !e.altKey) {
      e.preventDefault();
      editor?.commands.focus('start');
    }
  }

  // Keep Tab inside the editor content. Tiptap handles Tab in lists and
  // tables first; elsewhere Tab indents the current block or selection and
  // Shift+Tab outdents. At indent 0, Shift+Tab still goes back to the title.
  function onEditorKeydown(e: KeyboardEvent) {
    const isTab = e.key === 'Tab' || e.key === 'ISO_Left_Tab';
    if (!isTab || e.isComposing || e.keyCode === 229 || e.ctrlKey || e.metaKey || e.altKey) return;
    if (e.defaultPrevented) return;
    const target = e.target as HTMLElement | null;
    if (target?.closest('input, textarea, select, button')) return;
    const backwards = e.shiftKey || e.key === 'ISO_Left_Tab';
    if (backwards) return;
    // Tiptap のショートカットが処理しなかった Tab でフォーカスを逃がさない。
    e.preventDefault();
  }

  // Enter on an empty indented line and Backspace at the start of an indented
  // line clear the indentation before the normal editor handling runs.
  function onEditorKeydownCapture(e: KeyboardEvent) {
    if (e.key !== 'Enter' && e.key !== 'Backspace') return;
    if (e.isComposing || e.keyCode === 229 || e.ctrlKey || e.metaKey || e.altKey || e.shiftKey) return;
    const target = e.target as HTMLElement | null;
    if (target?.closest('input, textarea, select, button')) return;
    const ed = editor;
    if (!ed) return;
    const info = currentBlockIndent(ed.state);
    if (!info || info.indent <= 0) return;
    if (e.key === 'Enter') {
      // 空の字下げ行では字下げだけを先に外し、通常の Enter 処理へ渡す。
      if (info.empty) ed.commands.clearBlockIndent();
      return;
    }
    if (ed.state.selection.$from.parentOffset === 0 && ed.commands.outdentBlock()) {
      e.preventDefault();
      e.stopPropagation();
    }
  }

  // While an IME is composing, keep saving and toolbar updates out of the
  // way; run them once the composition is committed.
  function pauseSaveForComposition() {
    clearTimeout(saveTimer);
    saveTimer = undefined;
  }

  function onEditorCompositionStart() {
    editorComposing = true;
    pauseSaveForComposition();
  }

  function onEditorCompositionEnd() {
    if (!editorComposing) return;
    editorComposing = false;
    refreshToolbar();
    if (dirty) markDirty();
  }

  function onEditorFocusOut() {
    if (!editorComposing) return;
    editorComposing = false;
    refreshToolbar();
    if (dirty) markDirty();
  }

  function onTitleCompositionStart() {
    titleComposing = true;
    pauseSaveForComposition();
  }

  function onTitleCompositionEnd() {
    if (!titleComposing) return;
    titleComposing = false;
    if (dirty) markDirty();
  }

  function onTitleFocusOut() {
    if (!titleComposing) return;
    titleComposing = false;
    if (dirty) markDirty();
  }

  /** Flush pending edits to disk right now (called before switching memos/views). */
  export function flush(): Promise<void> {
    return flushSave();
  }

  /** True while local edits are waiting to be saved. */
  export function isDirty(): boolean {
    return dirty || editorComposing || titleComposing;
  }

  /**
   * Applies a memo that changed on disk while it is open. Local edits win:
   * while the editor is dirty nothing is replaced.
   */
  export function applyExternal(next: MemoDetail): boolean {
    if (dirty || editorComposing || titleComposing || !editor || next.id !== currentId) return false;
    title = next.title ?? '';
    updatedAt = next.updatedAt;
    saveState = 'idle';
    applying = true;
    editor.commands.setContent(next.bodyHtml || '', { emitUpdate: false });
    applying = false;
    refreshToolbar();
    return true;
  }
</script>

<svelte:window onkeydown={onWindowKeydown} />

<main class="editor-pane" aria-label="エディタ">
  <header class="ed-head">
    {#if narrow}
      <button class="back-btn" aria-label="一覧に戻る" title="一覧に戻る" onclick={() => onBack?.()}>
        <ChevronLeft size={20} />
      </button>
    {/if}
    <div class="ed-meta">
      <span class="meta-date">{formatFullDate(updatedAt)}</span>
      {#if saveText}
        <span class="meta-dot" aria-hidden="true">·</span>
        <span class="meta-save" class:error={saveState === 'error'} aria-live="polite">{saveText}</span>
      {/if}
    </div>
  </header>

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
        oncompositionstart={onTitleCompositionStart}
        oncompositionend={onTitleCompositionEnd}
        onblur={onTitleFocusOut}
        onkeydown={onTitleKey}
      />

      <div class="editor-content" bind:this={editorEl}></div>
    </div>
  </div>

  <div class="toolbar" role="toolbar" aria-label="書式">
    <button class="tool-btn" tabindex="-1" title={`元に戻す (${mod}Z)`} aria-label="元に戻す" disabled={!marks.canUndo}
      onclick={() => editor?.chain().focus().undo().run()}>
      <Undo2 size={17} />
    </button>
    <button class="tool-btn" tabindex="-1" title={`やり直す (${mod}Shift+Z)`} aria-label="やり直す" disabled={!marks.canRedo}
      onclick={() => editor?.chain().focus().redo().run()}>
      <Redo2 size={17} />
    </button>
    <span class="tool-sep" aria-hidden="true"></span>
    <button class="tool-btn" tabindex="-1" class:is-active={marks.bold} title={`太字 (${mod}B)`} aria-label="太字" aria-pressed={marks.bold}
      onclick={() => editor?.chain().focus().toggleBold().run()}>
      <Bold size={17} />
    </button>
    <button class="tool-btn" tabindex="-1" class:is-active={marks.italic} title={`斜体 (${mod}I)`} aria-label="斜体" aria-pressed={marks.italic}
      onclick={() => editor?.chain().focus().toggleItalic().run()}>
      <Italic size={17} />
    </button>
    <button class="tool-btn" tabindex="-1" class:is-active={marks.underline} title={`下線 (${mod}U)`} aria-label="下線" aria-pressed={marks.underline}
      onclick={() => editor?.chain().focus().toggleUnderline().run()}>
      <Underline size={17} />
    </button>
    <button class="tool-btn" tabindex="-1" class:is-active={marks.strike} title="取り消し線" aria-label="取り消し線" aria-pressed={marks.strike}
      onclick={() => editor?.chain().focus().toggleStrike().run()}>
      <Strikethrough size={17} />
    </button>
    <button class="tool-btn" tabindex="-1" class:is-active={marks.code} title="インラインコード" aria-label="インラインコード" aria-pressed={marks.code}
      onclick={() => editor?.chain().focus().toggleCode().run()}>
      <Code size={17} />
    </button>
    <span class="tool-sep" aria-hidden="true"></span>
    <button class="tool-btn" tabindex="-1" class:is-active={marks.h2} title="見出し" aria-label="見出し" aria-pressed={marks.h2}
      onclick={() => editor?.chain().focus().toggleHeading({ level: 2 }).run()}>
      <Heading2 size={17} />
    </button>
    <button class="tool-btn" tabindex="-1" class:is-active={marks.bullet} title="箇条書き" aria-label="箇条書き" aria-pressed={marks.bullet}
      onclick={() => editor?.chain().focus().toggleBulletList().run()}>
      <List size={17} />
    </button>
    <button class="tool-btn" tabindex="-1" class:is-active={marks.ordered} title="番号付きリスト" aria-label="番号付きリスト" aria-pressed={marks.ordered}
      onclick={() => editor?.chain().focus().toggleOrderedList().run()}>
      <ListOrdered size={17} />
    </button>
    <button class="tool-btn" tabindex="-1" class:is-active={marks.task} title="チェックリスト" aria-label="チェックリスト" aria-pressed={marks.task}
      onclick={() => editor?.chain().focus().toggleTaskList().run()}>
      <ListTodo size={17} />
    </button>
    <button class="tool-btn" tabindex="-1" class:is-active={marks.quote} title="引用" aria-label="引用" aria-pressed={marks.quote}
      onclick={() => editor?.chain().focus().toggleBlockquote().run()}>
      <TextQuote size={17} />
    </button>
    <button class="tool-btn" tabindex="-1" class:is-active={marks.codeBlock} title="コードブロック" aria-label="コードブロック" aria-pressed={marks.codeBlock}
      onclick={() => editor?.chain().focus().toggleCodeBlock().run()}>
      <SquareCode size={17} />
    </button>
    <span class="tool-sep" aria-hidden="true"></span>
    <button class="tool-btn" tabindex="-1" title="インデントを減らす (Shift+Tab)" aria-label="インデントを減らす" disabled={!marks.canOutdent}
      onclick={() => editor?.chain().focus().outdentBlock().run()}>
      <IndentDecrease size={17} />
    </button>
    <button class="tool-btn" tabindex="-1" title="インデントを増やす (Tab)" aria-label="インデントを増やす" disabled={!marks.canIndent}
      onclick={() => editor?.chain().focus().indentBlock().run()}>
      <IndentIncrease size={17} />
    </button>
    <span class="tool-sep" aria-hidden="true"></span>
    <button class="tool-btn" tabindex="-1" title="区切り線" aria-label="区切り線"
      onclick={() => editor?.chain().focus().setHorizontalRule().run()}>
      <Minus size={17} />
    </button>
    <span class="tool-sep" aria-hidden="true"></span>
    <button class="tool-btn" tabindex="-1" class:is-active={marks.table} title="表を挿入" aria-label="表を挿入" aria-pressed={marks.table}
      onclick={insertTable}>
      <Table2 size={17} />
    </button>
  </div>

  {#if cellMenu}
    <div class="cell-menu-backdrop" role="presentation" onpointerdown={() => (cellMenu = null)}></div>
    <div class="cell-menu" role="menu" aria-label="セルの操作" style={`left:${cellMenu.left}px; top:${cellMenu.top}px`}>
      <button class="cell-menu-item" role="menuitem" onclick={() => runTableAction('rowBefore')}>上に行を追加</button>
      <button class="cell-menu-item" role="menuitem" onclick={() => runTableAction('rowAfter')}>下に行を追加</button>
      <button class="cell-menu-item" role="menuitem" onclick={() => runTableAction('colBefore')}>左に列を追加</button>
      <button class="cell-menu-item" role="menuitem" onclick={() => runTableAction('colAfter')}>右に列を追加</button>
      <span class="cell-menu-sep" aria-hidden="true"></span>
      <button class="cell-menu-item" role="menuitem" onclick={() => runTableAction('rowDelete')}>この行を削除</button>
      <button class="cell-menu-item" role="menuitem" onclick={() => runTableAction('colDelete')}>この列を削除</button>
      <span class="cell-menu-sep" aria-hidden="true"></span>
      <button class="cell-menu-item danger" role="menuitem" onclick={() => runTableAction('tableDelete')}>表を削除</button>
    </div>
  {/if}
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
    display: flex;
    flex-shrink: 0;
    flex-wrap: wrap;
    align-items: center;
    justify-content: center;
    gap: 1px;
    padding: 6px 14px;
    border-top: 1px solid var(--border);
    background: var(--bg);
  }

  .tool-btn {
    display: grid;
    place-items: center;
    width: 30px;
    height: 30px;
    border-radius: 7px;
    color: var(--text-secondary);
    transition: background 0.1s ease, color 0.1s ease, transform 0.1s ease;
  }

  .tool-btn:hover:not(:disabled) {
    background: var(--bg-hover);
    color: var(--text);
  }

  .tool-btn:active:not(:disabled) {
    transform: scale(0.86);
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

  .cell-menu-backdrop {
    position: fixed;
    inset: 0;
    z-index: 80;
  }

  .cell-menu {
    position: fixed;
    z-index: 85;
    min-width: 184px;
    animation: menu-in 0.15s var(--ease-out);
    padding: 5px;
    border: 1px solid var(--border);
    border-radius: 12px;
    background: var(--bg);
    box-shadow: var(--shadow-md);
  }

  .cell-menu-item {
    display: flex;
    align-items: center;
    width: 100%;
    padding: 7px 9px;
    border-radius: 8px;
    font-size: 13px;
    color: var(--text);
    text-align: left;
    transition: background 0.1s ease;
  }

  .cell-menu-item:hover {
    background: var(--bg-hover);
  }

  .cell-menu-item.danger {
    color: var(--accent-ink);
  }

  .cell-menu-sep {
    display: block;
    height: 1px;
    margin: 4px 7px;
    background: var(--border);
  }

  .editor-content {
    padding-top: 2px;
  }

  @media (max-width: 840px) {
    .ed-head {
      height: 42px;
      padding: 0 10px;
    }

    .ed-inner {
      padding: 4px 16px 32px;
    }

    .title-input {
      font-size: 24px;
    }

    /* 狭い画面では書式ボタンを 9 個 × 2 段に並べる。 */
    .toolbar {
      display: grid;
      grid-template-columns: repeat(9, minmax(0, 1fr));
      gap: 2px;
      padding: 6px 4px;
    }

    .tool-sep {
      display: none;
    }

    .tool-btn {
      justify-self: center;
      width: 100%;
      max-width: 44px;
      height: 40px;
      border-radius: 11px;
    }

    .tool-btn :global(svg) {
      width: 20px;
      height: 20px;
    }
  }
</style>
