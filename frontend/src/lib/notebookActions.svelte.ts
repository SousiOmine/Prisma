// ノートブックの作成・名前変更・削除。

import { AppService } from '../../bindings/github.com/SousiOmine/Prisma';
import type { NotebookDeleteInfo } from '../../bindings/github.com/SousiOmine/Prisma/internal/core/models';
import { errorMessage } from './format';
import { notebookSubtreeIds } from './notebooks';
import type { createToast } from './toast.svelte';
import type { FlatNotebook } from './types';
import type { WorkspaceState } from './workspaceState.svelte';

export interface NotebookActionDeps {
  toast: ReturnType<typeof createToast>;
  flush: () => Promise<void> | undefined;
  loadNotebooks: () => Promise<boolean>;
  loadTags: () => Promise<void>;
  loadMemos: () => Promise<void>;
  loadTrash: () => Promise<void>;
}

export function createNotebookActions(s: WorkspaceState, deps: NotebookActionDeps) {
  async function createNotebook(libraryId: string, parentId: string, name: string): Promise<boolean> {
    try {
      await AppService.CreateNotebook(libraryId, parentId, name);
      await deps.loadNotebooks();
      return true;
    } catch (err) {
      deps.toast.show(errorMessage(err));
      return false;
    }
  }

  function openRenameNotebook(nb: FlatNotebook) {
    s.renameBusy = false;
    s.renameTarget = nb;
  }

  async function renameNotebook(name: string) {
    const target = s.renameTarget;
    const lib = s.activeLibraryId;
    if (!target || !lib) return;
    s.renameBusy = true;
    try {
      await deps.flush();
      await AppService.RenameNotebook(lib, target.id, name);
      s.renameTarget = null;
      if (lib !== s.activeLibraryId) return;
      const loaded = await deps.loadNotebooks();
      if (!loaded) return;
      if (s.viewKind === 'notebook' && !s.notebooks.some((n) => n.id === s.viewNotebookId)) {
        s.viewKind = 'all';
        s.viewNotebookId = '';
        s.searchQuery = '';
        await deps.loadMemos();
      }
      const openMemo = s.currentMemo;
      if (openMemo && openMemo.notebookId && !s.notebooks.some((n) => n.id === openMemo.notebookId)) {
        s.memoSeq.invalidate();
        s.selectedMemoId = '';
        s.currentMemo = null;
        s.memoLoading = false;
      }
      deps.toast.show('ノートブックの名前を変更しました');
    } finally {
      s.renameBusy = false;
    }
  }

  async function deleteNotebook(nb: FlatNotebook, allowedOthers: string[] | null) {
    const lib = s.activeLibraryId;
    if (!lib) return;
    const affected = notebookSubtreeIds(s.notebooks, nb.id);
    try {
      await deps.flush();
      const count = await AppService.DeleteNotebook(lib, nb.id, allowedOthers);
      if (lib !== s.activeLibraryId) return;
      if (s.viewKind === 'notebook' && affected.has(s.viewNotebookId)) {
        s.viewKind = 'all';
        s.viewNotebookId = '';
        s.searchQuery = '';
      }
      if (s.currentMemo && affected.has(s.currentMemo.notebookId)) {
        s.memoSeq.invalidate();
        s.selectedMemoId = '';
        s.currentMemo = null;
        s.memoLoading = false;
      }
      deps.toast.show(
        count > 0
          ? `ノートブックを削除し、${count}件のメモをゴミ箱に移動しました`
          : 'ノートブックを削除しました',
      );
    } catch (err) {
      deps.toast.show(errorMessage(err));
    } finally {
      if (lib === s.activeLibraryId) {
        await deps.loadNotebooks();
        void deps.loadTags();
        if (s.viewKind === 'notebook' && !s.notebooks.some((n) => n.id === s.viewNotebookId)) {
          s.viewKind = 'all';
          s.viewNotebookId = '';
          s.searchQuery = '';
        }
        const openMemo = s.currentMemo;
        if (openMemo && openMemo.notebookId && !s.notebooks.some((n) => n.id === openMemo.notebookId)) {
          s.memoSeq.invalidate();
          s.selectedMemoId = '';
          s.currentMemo = null;
          s.memoLoading = false;
        }
        if (s.viewKind === 'trash') await deps.loadTrash();
        else await deps.loadMemos();
      }
    }
  }

  // 確認文にパスを出すとき、改行や双方向制御文字で見た目が変わらないようにする。
  function displayPath(p: string): string {
    return p.replace(
      /[\u0000-\u001f\u007f-\u009f\u061c\u200b-\u200f\u2028\u2029\u202a-\u202e\u2060-\u2064\u2066-\u2069\ufeff]/g,
      '\ufffd',
    );
  }

  async function askDeleteNotebook(nb: FlatNotebook) {
    const lib = s.activeLibraryId;
    if (!lib || s.confirm || s.confirmBusy) return;
    const seq = s.notebookDeleteSeq.begin();
    let info: NotebookDeleteInfo | null;
    try {
      info = await AppService.GetNotebookDeleteInfo(lib, nb.id);
    } catch (err) {
      if (s.notebookDeleteSeq.isCurrent(seq)) deps.toast.show(errorMessage(err));
      return;
    }
    if (!s.notebookDeleteSeq.isCurrent(seq) || lib !== s.activeLibraryId || !info || s.confirm || s.confirmBusy)
      return;
    const rawOthers = info.others ?? [];
    if (rawOthers.length === 0) {
      s.confirm = {
        title: 'ノートブックを削除',
        message: `「${displayPath(nb.name)}」とサブノートブックを削除します。中のメモはゴミ箱に移動します。`,
        confirmLabel: '削除',
        action: async () => {
          await deleteNotebook(nb, null);
        },
      };
      return;
    }
    s.confirm = {
      title: 'ノートブックを削除',
      message: [
        `「${displayPath(nb.name)}」とサブノートブックを削除します。`,
        info.memos > 0 ? `中のメモ ${info.memos} 件はゴミ箱に移動します。` : '中のメモはありません。',
        `メモ以外のファイルやフォルダが ${rawOthers.length} 件あり、これらも削除されます。`,
      ].join('\n'),
      details: rawOthers.map(displayPath),
      confirmLabel: '削除',
      action: async () => {
        await deleteNotebook(nb, rawOthers);
      },
    };
  }

  return {
    createNotebook,
    openRenameNotebook,
    renameNotebook,
    askDeleteNotebook,
  };
}
