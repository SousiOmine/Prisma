<script lang="ts">
  import { onMount } from 'svelte';
  import { Editor } from '@tiptap/core';
  import type { LucideIcon } from '@lucide/svelte';
  import {
    Bold,
    ChevronLeft,
    Code,
    Heading2,
    ImagePlus,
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
  import { currentBlockIndent } from './indent';
  import { createEditorExtensions } from './editorExtensions';
  import { MAX_SOURCE_IMAGE_BYTES, compressImage } from './imageCompress';
  import { isMemoDragType } from './memoDrag';
  import {
    IMAGE_ACCEPT,
    MAX_IMAGE_BYTES,
    UNSUPPORTED_IMAGE_MESSAGE,
    clipboardImageFiles,
    fileToBase64,
    isSupportedImageType,
    selectImageFiles,
  } from './imageAttach';
  import type { EditorView } from '@tiptap/pm/view';
  import './editorShared.css';

  interface Props {
    memo: MemoDetail;
    libraryId: string;
    narrow?: boolean;
    /** 「圧縮する」なら添付時に画像を縮小して WebP へ変換する。 */
    imageQuality?: 'compress' | 'original';
    focusTitleToken?: number;
    onSaved: (d: MemoDetail) => void;
    onError: (msg: string) => void;
    onBack?: () => void;
  }

  let {
    memo,
    libraryId,
    narrow = false,
    imageQuality = 'compress',
    focusTitleToken = 0,
    onSaved,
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
  let saveState = $state<'idle' | 'saving' | 'saved' | 'error'>('idle');
  // アップロード中の画像の枚数。0 より大きい間は見出しに「画像を追加中…」を出す。
  let imageBusy = $state(0);
  // 本文に一時的に入っている blob: / data: の画像を添付へ移す処理。
  const pendingImageSrcs = new Set<string>();
  // 変換に失敗した src。編集中のたびに同じ画像を何度も試さない。
  const failedInlineSrcs = new Set<string>();
  const imageJobs = new Set<Promise<void>>();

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
    imageBusy > 0
      ? '画像を追加中…'
      : saveState === 'saving'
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
  // ファイル選択を開いた時点のカーソル位置。画像はここに挿入する。
  let imagePickPos = 0;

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
      extensions: createEditorExtensions({
        resizableTables: true,
        resizableImages: true,
        placeholder: 'ここに書き留める…',
      }),
      content: memo.bodyHtml || '',
      editorProps: {
        handlePaste: (_view, event) => onEditorPaste(event),
        handleDrop: (view, event, _slice, moved) => onEditorDrop(view, event, moved),
      },
      onUpdate: () => {
        if (!applying) {
          scanInlineImages();
          markDirty();
        }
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
      const pending = flushSave();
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
    // 破棄やメモ切替のあとでも保存できるよう、編集器は呼び出した時点のものを覚えておく。
    const ed = editor;
    clearTimeout(saveTimer);
    saveTimer = undefined;
    // 進行中の保存があれば終わるまで待つ。終了やノートブック削除の前に
    // 呼ばれたとき、保存が終わる前にファイルが動かないようにする。
    while (saving) {
      await saving;
    }
    // blob: / data: の画像や貼り付け中の画像があれば、終わるのを待ってから本文を保存する。
    // 待つものが無いときは待たずに進める（破棄直前の同期呼び出しでも保存するため）。
    if (imageJobs.size > 0) await waitForImageJobs();
    if (!dirty || !ed) return;
    const id = currentId;
    const t = title;
    const html = ed.getHTML();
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

  // クリップボードの画像を貼り付ける。文章が一緒に入っているときは通常の貼り付けに任せる。
  function onEditorPaste(event: ClipboardEvent): boolean {
    const ed = editor;
    if (!ed) return false;
    const { files, unsupported } = clipboardImageFiles(event.clipboardData);
    if (files.length === 0) {
      if (unsupported.length > 0) {
        onError(UNSUPPORTED_IMAGE_MESSAGE);
        return true;
      }
      return false;
    }
    event.preventDefault();
    // 選択範囲の削除は待たずに今すぐ行う。待つ間の入力まで消さないため。
    const { from, to } = ed.state.selection;
    if (to > from) ed.chain().deleteRange({ from, to }).run();
    void insertImageFiles(files, from);
    return true;
  }

  // 画像ファイルをエディタへドロップしたとき、落とした位置に挿入する。
  function onEditorDrop(view: EditorView, event: DragEvent, moved: boolean): boolean {
    if (moved || !event.dataTransfer) return false;
    const dt = event.dataTransfer;
    // メモ一覧の行のドラッグは画像でもファイルでもないので、本文に入れない。
    if (isMemoDragType(dt.types)) return true;
    const all = Array.from(dt.files);
    if (all.length === 0) return false;
    // ファイルを落としたら、WebView がそのファイルへ移動しないよう必ず止める。
    event.preventDefault();
    const files = selectImageFiles(all);
    if (files.length === 0) {
      if (all.some((f) => f.type === '' || f.type.toLowerCase().startsWith('image/'))) {
        onError(UNSUPPORTED_IMAGE_MESSAGE);
      }
      return true;
    }
    const at = view.posAtCoords({ left: event.clientX, top: event.clientY })?.pos ?? view.state.selection.from;
    void insertImageFiles(files, at);
    return true;
  }

  function openImagePicker() {
    const ed = editor;
    if (!ed || !imageInput) return;
    imagePickPos = ed.state.selection.from;
    imageInput.click();
  }

  function onImageInputChange() {
    const input = imageInput;
    if (!input?.files) return;
    const all = Array.from(input.files);
    input.value = '';
    const files = selectImageFiles(all);
    if (files.length < all.length) onError(UNSUPPORTED_IMAGE_MESSAGE);
    if (files.length > 0) void insertImageFiles(files, imagePickPos);
  }

  // 設定に応じて画像を圧縮してから保存する。元の画質を選んでいるときはそのまま。
  async function prepareImageBlob(blob: Blob): Promise<Blob> {
    if (imageQuality !== 'compress') return blob;
    if (blob.size > MAX_SOURCE_IMAGE_BYTES) throw new Error('画像が大きすぎます（100MBまで）');
    return compressImage(blob);
  }

  // 画像を添付フォルダへ保存し、終わったものから順にエディタへ挿入する。
  // 圧縮と保存の間も imageJobs に入れて、メモ切替や終了の保存が待てるようにする。
  function insertImageFiles(files: File[], pos: number, endPos: number = pos): Promise<void> {
    const memoId = currentId;
    const job = (async () => {
      if (!editor) return;
      imageBusy++;
      try {
        const nodes: Array<{ type: 'image'; attrs: { src: string; alt: string } }> = [];
        for (const file of files) {
          // 保存中に別のメモへ移ったら、残りは挿入しない。
          if (currentId !== memoId) return;
          const label = file.name && file.name !== 'image.png' ? file.name : '画像';
          let prepared: Blob;
          try {
            prepared = await prepareImageBlob(file);
          } catch (err) {
            onError(errorMessage(err));
            continue;
          }
          if (prepared.size > MAX_IMAGE_BYTES) {
            onError(`${label}は大きすぎます（20MBまで）`);
            continue;
          }
          let data: string;
          try {
            data = await fileToBase64(prepared);
          } catch (err) {
            onError(errorMessage(err));
            continue;
          }
          try {
            const att = await AppService.AddMemoImage(libraryId, memoId, data);
            if (att) nodes.push({ type: 'image', attrs: { src: att.src, alt: label } });
          } catch (err) {
            onError(errorMessage(err));
          }
        }
        if (nodes.length === 0 || currentId !== memoId) return;
        const cur = editor;
        if (!cur) return;
        const size = cur.state.doc.content.size;
        const from = Math.max(0, Math.min(pos, size));
        const to = Math.max(from, Math.min(endPos, size));
        if (to > from) cur.chain().focus().deleteRange({ from, to }).run();
        cur.chain().focus().insertContentAt(from, nodes).run();
      } finally {
        imageBusy--;
      }
    })();
    imageJobs.add(job);
    void job.finally(() => imageJobs.delete(job));
    return job;
  }

  // WebKitGTK の貼り付けイベントは clipboardData が空で、OS の貼り付けが
  // <img src="blob:…"> を直接本文へ入れる。本文に一時的に入った blob: と
  // data:image/ の画像を添付フォルダへ保存し、相対パスの src に置き換える。
  function scanInlineImages() {
    if (!editor) return;
    const found = new Set<string>();
    for (const el of editorEl.querySelectorAll('img[src^="blob:"], img[src^="data:image/"]')) {
      const src = el.getAttribute('src') ?? '';
      if (isInlineImageSrc(src) && !pendingImageSrcs.has(src) && !failedInlineSrcs.has(src)) found.add(src);
    }
    for (const src of found) void storeInlineImage(src);
  }

  function isInlineImageSrc(src: string): boolean {
    if (src.startsWith('blob:')) return true;
    const m = /^data:([^;,]+)[;,]/.exec(src);
    return !!m && isSupportedImageType(m[1]);
  }

  async function inlineImageBlob(src: string): Promise<Blob> {
    const res = await fetch(src);
    if (!res.ok) throw new Error('画像を読み込めませんでした');
    return res.blob();
  }

  function storeInlineImage(src: string): Promise<void> {
    pendingImageSrcs.add(src);
    imageBusy++;
    const memoId = currentId;
    const job = (async () => {
      try {
        const blob = await inlineImageBlob(src);
        const prepared = await prepareImageBlob(blob);
        if (prepared.size > MAX_IMAGE_BYTES) throw new Error('画像が大きすぎます（20MBまで）');
        const data = await fileToBase64(prepared);
        const att = await AppService.AddMemoImage(libraryId, memoId, data);
        if (!att || currentId !== memoId) return;
        replaceImageSrc(src, att.src);
      } catch (err) {
        onError(errorMessage(err));
        failedInlineSrcs.add(src);
        // blob: は保存しても意味がないので取り除く。data: は自己完結なので残す。
        if (currentId === memoId && src.startsWith('blob:')) removeImageBySrc(src);
      } finally {
        pendingImageSrcs.delete(src);
        imageBusy--;
      }
    })();
    imageJobs.add(job);
    void job.finally(() => imageJobs.delete(job));
    return job;
  }

  async function waitForImageJobs(): Promise<void> {
    while (imageJobs.size > 0) {
      await Promise.allSettled([...imageJobs]);
    }
  }

  function replaceImageSrc(from: string, to: string) {
    const ed = editor;
    if (!ed || from === to) return;
    const tr = ed.state.tr;
    let changed = false;
    ed.state.doc.descendants((node, pos) => {
      if (node.type.name === 'image' && node.attrs.src === from) {
        tr.setNodeMarkup(pos, undefined, { ...node.attrs, src: to });
        changed = true;
      }
    });
    if (changed) {
      // 添付への置き換えは利用者の編集ではないので、Undo の対象にしない。
      tr.setMeta('addToHistory', false);
      ed.view.dispatch(tr);
    }
  }

  function removeImageBySrc(src: string) {
    const ed = editor;
    if (!ed) return;
    const targets: Array<{ pos: number; size: number }> = [];
    ed.state.doc.descendants((node, pos) => {
      if (node.type.name === 'image' && node.attrs.src === src) targets.push({ pos, size: node.nodeSize });
    });
    if (targets.length === 0) return;
    const tr = ed.state.tr;
    for (const t of targets.reverse()) tr.delete(t.pos, t.pos + t.size);
    tr.setMeta('addToHistory', false);
    ed.view.dispatch(tr);
  }

  // 書式ツールバーのボタン。並び順と区切り線の位置はこの配列だけで決める。
  type ToolbarButton = {
    kind: 'button';
    icon: LucideIcon;
    /** aria-label。各ボタンで一意なので {#each} のキーにも使う。 */
    label: string;
    title: string;
    /** トグルボタンの状態。aria-pressed と class:is-active に使う。 */
    pressed?: boolean;
    disabled?: boolean;
    run: () => void;
  };
  type ToolbarItem = ToolbarButton | { kind: 'separator' };

  const toolbarItems = $derived<ToolbarItem[]>([
    {
      kind: 'button',
      icon: Undo2,
      label: '元に戻す',
      title: `元に戻す (${mod}Z)`,
      disabled: !marks.canUndo,
      run: () => editor?.chain().focus().undo().run(),
    },
    {
      kind: 'button',
      icon: Redo2,
      label: 'やり直す',
      title: `やり直す (${mod}Shift+Z)`,
      disabled: !marks.canRedo,
      run: () => editor?.chain().focus().redo().run(),
    },
    { kind: 'separator' },
    {
      kind: 'button',
      icon: Bold,
      label: '太字',
      title: `太字 (${mod}B)`,
      pressed: marks.bold,
      run: () => editor?.chain().focus().toggleBold().run(),
    },
    {
      kind: 'button',
      icon: Italic,
      label: '斜体',
      title: `斜体 (${mod}I)`,
      pressed: marks.italic,
      run: () => editor?.chain().focus().toggleItalic().run(),
    },
    {
      kind: 'button',
      icon: Underline,
      label: '下線',
      title: `下線 (${mod}U)`,
      pressed: marks.underline,
      run: () => editor?.chain().focus().toggleUnderline().run(),
    },
    {
      kind: 'button',
      icon: Strikethrough,
      label: '取り消し線',
      title: '取り消し線',
      pressed: marks.strike,
      run: () => editor?.chain().focus().toggleStrike().run(),
    },
    {
      kind: 'button',
      icon: Code,
      label: 'インラインコード',
      title: 'インラインコード',
      pressed: marks.code,
      run: () => editor?.chain().focus().toggleCode().run(),
    },
    { kind: 'separator' },
    {
      kind: 'button',
      icon: Heading2,
      label: '見出し',
      title: '見出し',
      pressed: marks.h2,
      run: () => editor?.chain().focus().toggleHeading({ level: 2 }).run(),
    },
    {
      kind: 'button',
      icon: List,
      label: '箇条書き',
      title: '箇条書き',
      pressed: marks.bullet,
      run: () => editor?.chain().focus().toggleBulletList().run(),
    },
    {
      kind: 'button',
      icon: ListOrdered,
      label: '番号付きリスト',
      title: '番号付きリスト',
      pressed: marks.ordered,
      run: () => editor?.chain().focus().toggleOrderedList().run(),
    },
    {
      kind: 'button',
      icon: ListTodo,
      label: 'チェックリスト',
      title: 'チェックリスト',
      pressed: marks.task,
      run: () => editor?.chain().focus().toggleTaskList().run(),
    },
    {
      kind: 'button',
      icon: TextQuote,
      label: '引用',
      title: '引用',
      pressed: marks.quote,
      run: () => editor?.chain().focus().toggleBlockquote().run(),
    },
    {
      kind: 'button',
      icon: SquareCode,
      label: 'コードブロック',
      title: 'コードブロック',
      pressed: marks.codeBlock,
      run: () => editor?.chain().focus().toggleCodeBlock().run(),
    },
    { kind: 'separator' },
    {
      kind: 'button',
      icon: IndentDecrease,
      label: 'インデントを減らす',
      title: 'インデントを減らす (Shift+Tab)',
      disabled: !marks.canOutdent,
      run: () => editor?.chain().focus().outdentBlock().run(),
    },
    {
      kind: 'button',
      icon: IndentIncrease,
      label: 'インデントを増やす',
      title: 'インデントを増やす (Tab)',
      disabled: !marks.canIndent,
      run: () => editor?.chain().focus().indentBlock().run(),
    },
    { kind: 'separator' },
    {
      kind: 'button',
      icon: Minus,
      label: '区切り線',
      title: '区切り線',
      run: () => editor?.chain().focus().setHorizontalRule().run(),
    },
    { kind: 'separator' },
    {
      kind: 'button',
      icon: Table2,
      label: '表を挿入',
      title: '表を挿入',
      pressed: marks.table,
      run: insertTable,
    },
    {
      kind: 'button',
      icon: ImagePlus,
      label: '画像を挿入',
      title: '画像を挿入',
      run: openImagePicker,
    },
  ]);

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
    return dirty || editorComposing || titleComposing || imageBusy > 0;
  }

  /**
   * Applies a memo that changed on disk while it is open. Local edits win:
   * while the editor is dirty nothing is replaced.
   */
  export function applyExternal(next: MemoDetail): boolean {
    if (dirty || editorComposing || titleComposing || imageBusy > 0 || !editor || next.id !== currentId) return false;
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

  <input
    bind:this={imageInput}
    class="image-input"
    type="file"
    accept={IMAGE_ACCEPT}
    multiple
    tabindex="-1"
    onchange={onImageInputChange}
  />

  <div class="toolbar" role="toolbar" aria-label="書式">
    {#each toolbarItems as item, index (item.kind === 'separator' ? `sep-${index}` : item.label)}
      {#if item.kind === 'separator'}
        <span class="tool-sep" aria-hidden="true"></span>
      {:else}
        {@const Icon = item.icon}
        <button
          class="tool-btn"
          class:is-active={item.pressed}
          tabindex="-1"
          title={item.title}
          aria-label={item.label}
          aria-pressed={item.pressed}
          disabled={item.disabled}
          onclick={item.run}
        >
          <Icon size={17} />
        </button>
      {/if}
    {/each}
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

  .meta-save.error {
    color: var(--accent-ink);
  }

  /* display: none にするとファイル選択を開けない環境があるため、見えない位置に置く。 */
  .image-input {
    position: absolute;
    width: 1px;
    height: 1px;
    margin: -1px;
    padding: 0;
    border: 0;
    overflow: hidden;
    clip-path: inset(50%);
    white-space: nowrap;
    opacity: 0;
    pointer-events: none;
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

  @media (max-width: 840px) {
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
