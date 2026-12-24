// メモの別ノートブックへの移動と、一覧の行のドラッグ&ドロップ。

import { AppService } from '../../bindings/github.com/SousiOmine/Prisma';
import type { MemoDetail } from '../../bindings/github.com/SousiOmine/Prisma/internal/core/models';
import { errorMessage } from './format';
import type { createToast } from './toast.svelte';
import type { WorkspaceState } from './workspaceState.svelte';

export interface MemoMoveDeps {
  toast: ReturnType<typeof createToast>;
  flush: () => Promise<void> | undefined;
  loadMemos: () => Promise<void>;
  loadNotebooks: () => Promise<boolean>;
  handleTrash: (id: string) => Promise<void>;
}

export function createMemoMove(s: WorkspaceState, deps: MemoMoveDeps) {
  function openMoveDialog(id: string) {
    s.moveTargetId = id;
  }

  function closeMoveDialog() {
    if (!s.moveBusy) s.moveTargetId = '';
  }

  async function moveMemoById(id: string, targetNotebookId: string): Promise<MemoDetail | null> {
    const lib = s.activeLibraryId;
    if (!lib || !id) return null;
    await deps.flush();
    if (lib !== s.activeLibraryId) return null;
    const d = await AppService.MoveMemo(lib, id, targetNotebookId);
    if (!d || lib !== s.activeLibraryId) return null;
    if (s.currentMemo?.id === id) s.currentMemo = d;
    return d;
  }

  async function moveMemoToNotebook(targetNotebookId: string) {
    const id = s.moveTargetId;
    if (!id || s.moveBusy) return;
    s.moveBusy = true;
    try {
      const d = await moveMemoById(id, targetNotebookId);
      if (!d) return;
      s.moveTargetId = '';
      deps.toast.show('メモを移動しました');
      await Promise.all([deps.loadMemos(), deps.loadNotebooks()]);
    } catch (err) {
      deps.toast.show(errorMessage(err));
    } finally {
      s.moveBusy = false;
    }
  }

  // メモ一覧の行をドラッグし始めたとき。どこから来たメモかを覚える。
  function beginMemoDrag(id: string) {
    const m = s.memos.find((x) => x.id === id) ?? (s.currentMemo?.id === id ? s.currentMemo : null);
    if (!m) return;
    s.draggingMemo = { id, notebookId: m.notebookId ?? '' };
  }

  function endMemoDrag() {
    s.draggingMemo = null;
  }

  // サイドバーのノートブックへメモをドロップしたとき。空文字は未分類。
  async function dropMemoOnNotebook(memoId: string, targetNotebookId: string) {
    s.draggingMemo = null;
    if (s.moveBusy) return;
    // ドロップ時点の所属で判定し直す。ドラッグ中に外部で移動されていても正しく扱う。
    const m = s.memos.find((x) => x.id === memoId) ?? (s.currentMemo?.id === memoId ? s.currentMemo : null);
    if (!m || (m.notebookId ?? '') === targetNotebookId) return;
    s.moveBusy = true;
    try {
      const d = await moveMemoById(memoId, targetNotebookId);
      if (!d) return;
      deps.toast.show('メモを移動しました');
      await Promise.all([deps.loadMemos(), deps.loadNotebooks()]);
    } catch (err) {
      deps.toast.show(errorMessage(err));
    } finally {
      s.moveBusy = false;
    }
  }

  // サイドバーのごみ箱へメモをドロップしたとき。
  function dropMemoOnTrash(memoId: string) {
    s.draggingMemo = null;
    const m = s.memos.find((x) => x.id === memoId) ?? (s.currentMemo?.id === memoId ? s.currentMemo : null);
    if (!m) return;
    void deps.handleTrash(memoId);
  }

  return {
    openMoveDialog,
    closeMoveDialog,
    moveMemoToNotebook,
    beginMemoDrag,
    endMemoDrag,
    dropMemoOnNotebook,
    dropMemoOnTrash,
  };
}
