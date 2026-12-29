<script lang="ts">
  import { onMount } from 'svelte';
  import { Editor } from '@tiptap/core';
  import { ChevronLeft } from '@lucide/svelte';
  import type { MemoDetail } from '../../bindings/github.com/SousiOmine/Prisma/internal/core/models';
  import { formatFullDate } from './format';
  import { createEditorExtensions } from './editorExtensions';
  import { IMAGE_ACCEPT } from './imageAttach';
  import CellMenu from './CellMenu.svelte';
  import EditorToolbar from './EditorToolbar.svelte';
  import MemoSearchBar from './MemoSearchBar.svelte';
  import TagRow from './TagRow.svelte';
  import { createCellMenu } from './editorCellMenu.svelte';
  import { createEditorImages } from './editorImages.svelte';
  import { handleEditorKeydown, handleEditorKeydownCapture, handleTitleKeydown } from './editorKeys';
  import { createMemoSave } from './editorSave.svelte';
  import { createEditorToolbar } from './editorToolbarState.svelte';
  import { createMemoSearch } from './editorMemoSearch.svelte';
  import { createMemoTags } from './memoTags.svelte';
  import { openClickedLink } from './editorLinks';
  import './editorShared.css';

  interface Props {
    memo: MemoDetail;
    libraryId: string;
    narrow?: boolean;
    /** 「圧縮する」なら添付時に画像を縮小して WebP へ変換する。 */
    imageQuality?: 'compress' | 'original';
    focusTitleToken?: number;
    /** ライブラリにあるタグ名。入力中の候補に使う。 */
    tagOptions?: string[];
    onSaved: (d: MemoDetail) => void;
    onTagsChanged?: (d: MemoDetail) => void;
    onError: (msg: string) => void;
    onBack?: () => void;
  }

  let {
    memo,
    libraryId,
    narrow = false,
    imageQuality = 'compress',
    focusTitleToken = 0,
    tagOptions = [],
    onSaved,
    onTagsChanged,
    onError,
    onBack,
  }: Props = $props();

  const isMac = /Mac|iPhone|iPad/.test(navigator.platform);
  const mod = isMac ? '⌘' : 'Ctrl+';

  let title = $state('');
  let updatedAt = $state('');
  let titleEl = $state<HTMLInputElement | undefined>(undefined);
  let editorEl: HTMLDivElement;
  let imageInput = $state<HTMLInputElement | undefined>(undefined);
  let editor = $state.raw<Editor | null>(null);

  let currentId = '';
  let applying = false;
  let editorComposing = false;
  let titleComposing = false;
  let loadToken = 0;

  // 画像の添付（貼り付け・ドロップ・ファイル選択・本文に直接入った画像の保存）。
  const images = createEditorImages({
    getEditor: () => editor,
    getEditorEl: () => editorEl,
    getImageInput: () => imageInput,
    getMemoId: () => currentId,
    getLibraryId: () => libraryId,
    getQuality: () => imageQuality,
    onError: (msg) => onError(msg),
  });

  // 自動保存と、失敗した保存の再試行。
  const save = createMemoSave({
    getEditor: () => editor,
    getCurrentId: () => currentId,
    getTitle: () => title,
    getLibraryId: () => libraryId,
    isComposing: () => editorComposing || titleComposing,
    hasPendingImages: () => images.hasPendingImages(),
    waitForImages: () => images.waitForImages(),
    onError: (msg) => onError(msg),
    onSaved: (d) => onSaved(d),
    onUpdatedAt: (iso) => {
      updatedAt = iso;
    },
  });

  // タイトルの下のタグ。表示と保存の順番は memoTags が持つ。
  const tags = createMemoTags({
    getLibraryId: () => libraryId,
    getCurrentId: () => currentId,
    getTagOptions: () => tagOptions,
    onError: (msg) => onError(msg),
    onTagsChanged: (d) => onTagsChanged?.(d),
    onUpdatedAt: (iso) => {
      updatedAt = iso;
    },
  });

  function insertTable() {
    editor?.chain().focus().insertTable({ rows: 3, cols: 3, withHeaderRow: true }).run();
  }

  // 書式ツールバーのボタンと押下状態。
  const toolbar = createEditorToolbar({
    getEditor: () => editor,
    mod,
    onInsertTable: insertTable,
    onInsertImage: () => images.openPicker(),
  });

  // 表のセルの「⋯」ボタンから開くメニュー。
  const cellMenu = createCellMenu(() => editor);

  // メモ内検索（Ctrl+F / Cmd+F）。検索語は本文を書き換えず、一致を強調するだけ。
  const memoSearch = createMemoSearch({ getEditor: () => editor });

  const saveText = $derived(
    images.busy > 0
      ? '画像を追加中…'
      : save.state === 'saving'
        ? '保存中…'
        : save.state === 'saved'
          ? '保存しました'
          : save.state === 'error'
            ? '保存できませんでした'
            : '',
  );

  function onEditorClick(e: MouseEvent) {
    void openClickedLink(e, onError);
  }

  onMount(() => {
    editorEl.addEventListener('click', cellMenu.openFromClick);
    editorEl.addEventListener('click', onEditorClick);
    editorEl.addEventListener('keydown', handleEditorKeydown);
    editorEl.addEventListener('keydown', onEditorKeydownCapture, true);
    editorEl.addEventListener('compositionstart', onEditorCompositionStart);
    editorEl.addEventListener('compositionend', onEditorCompositionEnd);
    editorEl.addEventListener('focusout', onEditorFocusOut);
    const e = new Editor({
      element: editorEl,
      extensions: createEditorExtensions({
        resizableTables: true,
        resizableImages: true,
        placeholder: 'ここに書き留める…',
        memoSearch: true,
      }),
      content: memo.bodyHtml || '',
      editorProps: {
        handlePaste: (_view, event) => images.handlePaste(event),
        handleDrop: (view, event, _slice, moved) => images.handleDrop(view, event, moved),
      },
      onUpdate: () => {
        if (!applying) {
          images.scanInline();
          save.markDirty();
          // IME の変換中は強調を組み直さない。確定後にまとめて行う。
          if (!editorComposing) memoSearch.docChanged();
        }
      },
      onTransaction: () => {
        if (!editorComposing) toolbar.refresh();
      },
    });
    editor = e;
    currentId = memo.id;
    title = memo.title ?? '';
    updatedAt = memo.updatedAt;
    tags.sync(memo.tags);
    toolbar.refresh();
    memoSearch.reset();

    return () => {
      const pending = save.flush();
      save.dispose();
      editorEl.removeEventListener('click', cellMenu.openFromClick);
      editorEl.removeEventListener('click', onEditorClick);
      editorEl.removeEventListener('keydown', handleEditorKeydown);
      editorEl.removeEventListener('keydown', onEditorKeydownCapture, true);
      editorEl.removeEventListener('compositionstart', onEditorCompositionStart);
      editorEl.removeEventListener('compositionend', onEditorCompositionEnd);
      editorEl.removeEventListener('focusout', onEditorFocusOut);
      editorComposing = false;
      titleComposing = false;
      editor = null;
      // 保存と画像の変換が終わってから編集器を壊す。
      void pending.finally(() => e.destroy());
    };
  });

  // Load another memo into the same editor instance.
  $effect(() => {
    const m = memo;
    const e = editor;
    if (!e || !m || m.id === currentId) return;
    const token = ++loadToken;
    void (async () => {
      await save.flush();
      if (token !== loadToken) return;
      const cur = editor;
      if (!cur) return;
      editorComposing = false;
      titleComposing = false;
      currentId = m.id;
      title = m.title ?? '';
      updatedAt = m.updatedAt;
      tags.sync(m.tags);
      save.reset();
      memoSearch.reset();
      applying = true;
      cur.commands.setContent(m.bodyHtml || '', { emitUpdate: false });
      applying = false;
      toolbar.refresh();
    })();
  });

  // Focus the title after "new memo".
  $effect(() => {
    if (focusTitleToken > 0 && titleEl) {
      titleEl.focus();
    }
  });

  // Enter on an empty indented line and Backspace at the start of an indented
  // line clear the indentation before the normal editor handling runs.
  function onEditorKeydownCapture(e: KeyboardEvent) {
    handleEditorKeydownCapture(e, editor);
  }

  // While an IME is composing, keep saving and toolbar updates out of the
  // way; run them once the composition is committed.
  function onEditorCompositionStart() {
    editorComposing = true;
    save.pause();
  }

  function onEditorCompositionEnd() {
    if (!editorComposing) return;
    editorComposing = false;
    toolbar.refresh();
    memoSearch.docChanged();
    if (save.dirty) save.markDirty();
  }

  function onEditorFocusOut() {
    if (!editorComposing) return;
    editorComposing = false;
    toolbar.refresh();
    if (save.dirty) save.markDirty();
  }

  function onTitleCompositionStart() {
    titleComposing = true;
    save.pause();
  }

  function onTitleCompositionEnd() {
    if (!titleComposing) return;
    titleComposing = false;
    if (save.dirty) save.markDirty();
  }

  function onTitleFocusOut() {
    if (!titleComposing) return;
    titleComposing = false;
    if (save.dirty) save.markDirty();
  }

  /** Flush pending edits to disk right now (called before switching memos/views). */
  export async function flush(): Promise<void> {
    await save.flush();
    // タグの保存も終わるまで待つ。ゴミ箱移動や終了の前に書き込みを残さない。
    await tags.waitIdle();
  }

  /** True while local edits are waiting to be saved. */
  export function isDirty(): boolean {
    return save.dirty || editorComposing || titleComposing || images.busy > 0;
  }

  /**
   * Applies a memo that changed on disk while it is open. Local edits win:
   * while the editor is dirty nothing is replaced.
   */
  export function applyExternal(next: MemoDetail): boolean {
    if (save.dirty || editorComposing || titleComposing || images.busy > 0 || !editor || next.id !== currentId) {
      return false;
    }
    title = next.title ?? '';
    updatedAt = next.updatedAt;
    tags.sync(next.tags);
    save.setIdle();
    applying = true;
    editor.commands.setContent(next.bodyHtml || '', { emitUpdate: false });
    applying = false;
    toolbar.refresh();
    memoSearch.docChanged();
    return true;
  }
</script>

<svelte:window onkeydown={cellMenu.onWindowKeydown} />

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
        <span class="meta-save" class:error={save.state === 'error'} aria-live="polite">{saveText}</span>
      {/if}
    </div>
    <MemoSearchBar search={memoSearch} {mod} />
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
        oninput={() => save.markDirty()}
        oncompositionstart={onTitleCompositionStart}
        oncompositionend={onTitleCompositionEnd}
        onblur={onTitleFocusOut}
        onkeydown={(e) => handleTitleKeydown(e, editor)}
      />

      <TagRow tagState={tags} />

      <div class="editor-content" bind:this={editorEl}></div>
    </div>
  </div>

  <input
    bind:this={imageInput}
    class="image-input"
    type="file"
    accept={IMAGE_ACCEPT}
    multiple
    tabindex="-1"
    onchange={() => images.onInputChange()}
  />

  <EditorToolbar items={toolbar.items} />

  <CellMenu menu={cellMenu.menu} onAction={cellMenu.run} onClose={cellMenu.close} />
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

  .meta-save.error {
    color: var(--danger-ink);
  }

  /* display: none にするとファイル選択を開けない環境があるため、見えない位置に置く。 */
  .image-input {
    position: absolute;
    width: 1px;
    height: 1px;
    margin: -4px;
    padding: 0;
    border: 0;
    overflow: hidden;
    clip-path: inset(50%);
    white-space: nowrap;
    opacity: 0;
    pointer-events: none;
  }
</style>
