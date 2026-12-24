// エディタへの画像の添付。貼り付け・ドラッグ&ドロップ・ファイル選択で受け取った
// 画像を添付フォルダへ保存して本文に挿入する。WebKitGTK が本文へ直接入れた
// blob: / data: の画像も添付へ移し、相対パスの src に置き換える。

import type { Editor } from '@tiptap/core';
import type { EditorView } from '@tiptap/pm/view';
import { AppService } from '../../bindings/github.com/SousiOmine/Prisma';
import { errorMessage } from './format';
import { MAX_SOURCE_IMAGE_BYTES, compressImage } from './imageCompress';
import { isMemoDragType } from './memoDrag';
import {
  MAX_IMAGE_BYTES,
  UNSUPPORTED_IMAGE_MESSAGE,
  clipboardImageFiles,
  fileToBase64,
  isSupportedImageType,
  selectImageFiles,
} from './imageAttach';

export interface EditorImagesDeps {
  getEditor: () => Editor | null;
  /** 本文を描画している要素。本文に直接入った画像を探すのに使う。 */
  getEditorEl: () => HTMLElement;
  getImageInput: () => HTMLInputElement | undefined;
  /** 編集中のメモの ID。保存中に別のメモへ移ったら挿入しない。 */
  getMemoId: () => string;
  getLibraryId: () => string;
  /** 「圧縮する」なら添付時に画像を縮小して WebP へ変換する。 */
  getQuality: () => 'compress' | 'original';
  onError: (msg: string) => void;
}

export function createEditorImages(deps: EditorImagesDeps) {
  // アップロード中の画像の枚数。0 より大きい間は見出しに「画像を追加中…」を出す。
  let busy = $state(0);
  // 本文に一時的に入っている blob: / data: の画像を添付へ移す処理。
  const pendingImageSrcs = new Set<string>();
  // 変換に失敗した src。編集中のたびに同じ画像を何度も試さない。
  const failedInlineSrcs = new Set<string>();
  const imageJobs = new Set<Promise<void>>();
  // ファイル選択を開いた時点のカーソル位置。画像はここに挿入する。
  let pickPos = 0;

  // クリップボードの画像を貼り付ける。文章が一緒に入っているときは通常の貼り付けに任せる。
  function handlePaste(event: ClipboardEvent): boolean {
    const ed = deps.getEditor();
    if (!ed) return false;
    const { files, unsupported } = clipboardImageFiles(event.clipboardData);
    if (files.length === 0) {
      if (unsupported.length > 0) {
        deps.onError(UNSUPPORTED_IMAGE_MESSAGE);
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
  function handleDrop(view: EditorView, event: DragEvent, moved: boolean): boolean {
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
        deps.onError(UNSUPPORTED_IMAGE_MESSAGE);
      }
      return true;
    }
    const at = view.posAtCoords({ left: event.clientX, top: event.clientY })?.pos ?? view.state.selection.from;
    void insertImageFiles(files, at);
    return true;
  }

  function openPicker() {
    const ed = deps.getEditor();
    const input = deps.getImageInput();
    if (!ed || !input) return;
    pickPos = ed.state.selection.from;
    input.click();
  }

  function onInputChange() {
    const input = deps.getImageInput();
    if (!input?.files) return;
    const all = Array.from(input.files);
    input.value = '';
    const files = selectImageFiles(all);
    if (files.length < all.length) deps.onError(UNSUPPORTED_IMAGE_MESSAGE);
    if (files.length > 0) void insertImageFiles(files, pickPos);
  }

  // 設定に応じて画像を圧縮してから保存する。元の画質を選んでいるときはそのまま。
  async function prepareImageBlob(blob: Blob): Promise<Blob> {
    if (deps.getQuality() !== 'compress') return blob;
    if (blob.size > MAX_SOURCE_IMAGE_BYTES) throw new Error('画像が大きすぎます（100MBまで）');
    return compressImage(blob);
  }

  // 画像を添付フォルダへ保存し、終わったものから順にエディタへ挿入する。
  // 圧縮と保存の間も imageJobs に入れて、メモ切替や終了の保存が待てるようにする。
  function insertImageFiles(files: File[], pos: number, endPos: number = pos): Promise<void> {
    const memoId = deps.getMemoId();
    const job = (async () => {
      if (!deps.getEditor()) return;
      busy++;
      try {
        const nodes: Array<{ type: 'image'; attrs: { src: string; alt: string } }> = [];
        for (const file of files) {
          // 保存中に別のメモへ移ったら、残りは挿入しない。
          if (deps.getMemoId() !== memoId) return;
          const label = file.name && file.name !== 'image.png' ? file.name : '画像';
          let prepared: Blob;
          try {
            prepared = await prepareImageBlob(file);
          } catch (err) {
            deps.onError(errorMessage(err));
            continue;
          }
          if (prepared.size > MAX_IMAGE_BYTES) {
            deps.onError(`${label}は大きすぎます（20MBまで）`);
            continue;
          }
          let data: string;
          try {
            data = await fileToBase64(prepared);
          } catch (err) {
            deps.onError(errorMessage(err));
            continue;
          }
          try {
            const att = await AppService.AddMemoImage(deps.getLibraryId(), memoId, data);
            if (att) nodes.push({ type: 'image', attrs: { src: att.src, alt: label } });
          } catch (err) {
            deps.onError(errorMessage(err));
          }
        }
        if (nodes.length === 0 || deps.getMemoId() !== memoId) return;
        const cur = deps.getEditor();
        if (!cur) return;
        const size = cur.state.doc.content.size;
        const from = Math.max(0, Math.min(pos, size));
        const to = Math.max(from, Math.min(endPos, size));
        if (to > from) cur.chain().focus().deleteRange({ from, to }).run();
        cur.chain().focus().insertContentAt(from, nodes).run();
      } finally {
        busy--;
      }
    })();
    imageJobs.add(job);
    void job.finally(() => imageJobs.delete(job));
    return job;
  }

  // WebKitGTK の貼り付けイベントは clipboardData が空で、OS の貼り付けが
  // <img src="blob:…"> を直接本文へ入れる。本文に一時的に入った blob: と
  // data:image/ の画像を添付フォルダへ保存し、相対パスの src に置き換える。
  function scanInline() {
    if (!deps.getEditor()) return;
    const found = new Set<string>();
    for (const el of deps.getEditorEl().querySelectorAll('img[src^="blob:"], img[src^="data:image/"]')) {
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
    busy++;
    const memoId = deps.getMemoId();
    const job = (async () => {
      try {
        const blob = await inlineImageBlob(src);
        const prepared = await prepareImageBlob(blob);
        if (prepared.size > MAX_IMAGE_BYTES) throw new Error('画像が大きすぎます（20MBまで）');
        const data = await fileToBase64(prepared);
        const att = await AppService.AddMemoImage(deps.getLibraryId(), memoId, data);
        if (!att || deps.getMemoId() !== memoId) return;
        replaceImageSrc(src, att.src);
      } catch (err) {
        deps.onError(errorMessage(err));
        failedInlineSrcs.add(src);
        // blob: は保存しても意味がないので取り除く。data: は自己完結なので残す。
        if (deps.getMemoId() === memoId && src.startsWith('blob:')) removeImageBySrc(src);
      } finally {
        pendingImageSrcs.delete(src);
        busy--;
      }
    })();
    imageJobs.add(job);
    void job.finally(() => imageJobs.delete(job));
    return job;
  }

  function replaceImageSrc(from: string, to: string) {
    const ed = deps.getEditor();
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
    const ed = deps.getEditor();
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

  async function waitForImages(): Promise<void> {
    while (imageJobs.size > 0) {
      await Promise.allSettled([...imageJobs]);
    }
  }

  return {
    get busy() {
      return busy;
    },
    hasPendingImages: () => imageJobs.size > 0,
    waitForImages,
    handlePaste,
    handleDrop,
    openPicker,
    onInputChange,
    scanInline,
  };
}

export type EditorImages = ReturnType<typeof createEditorImages>;
