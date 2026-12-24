// メモの選択・新規作成・コピー・保存の反映・タグ変更・ゴミ箱へ移動。

import { AppService } from '../../bindings/github.com/SousiOmine/Prisma';
import type { MemoDetail } from '../../bindings/github.com/SousiOmine/Prisma/internal/core/models';
import { errorMessage } from './format';
import type { createToast } from './toast.svelte';
import { summaryOf } from './types';
import type { WorkspaceState } from './workspaceState.svelte';

export interface MemoActionDeps {
  toast: ReturnType<typeof createToast>;
  flush: () => Promise<void> | undefined;
  loadMemos: () => Promise<void>;
  loadCurrentView: () => Promise<void>;
  loadNotebooks: () => Promise<boolean>;
  loadTags: () => Promise<void>;
  closeMobileTrash: () => void;
}

export function createMemoActions(s: WorkspaceState, deps: MemoActionDeps) {
  async function selectMemo(id: string) {
    if (id === s.selectedMemoId) return;
    const seq = s.memoSeq.begin();
    await deps.flush();
    if (!s.memoSeq.isCurrent(seq)) return;
    s.selectedMemoId = id;
    s.memoLoading = true;
    try {
      const d = await AppService.GetMemo(s.activeLibraryId, id);
      if (!s.memoSeq.isCurrent(seq)) return;
      if (d) {
        s.currentMemo = d;
      } else if (s.selectedMemoId === id) {
        // 一覧が古くて、外部で消されたメモを選んだとき。開いていたメモに戻す。
        s.selectedMemoId = s.currentMemo?.id ?? '';
        deps.toast.show('メモが見つからなくなりました');
      }
    } catch (err) {
      if (!s.memoSeq.isCurrent(seq)) return;
      if (s.selectedMemoId === id) s.selectedMemoId = s.currentMemo?.id ?? '';
      deps.toast.show(errorMessage(err));
    } finally {
      if (s.memoSeq.isCurrent(seq)) s.memoLoading = false;
    }
  }

  async function newMemo() {
    const lib = s.activeLibraryId;
    if (!lib || s.viewKind === 'trash') return;
    await deps.flush();
    const notebookId = s.viewKind === 'notebook' ? s.viewNotebookId : '';
    try {
      let d = await AppService.CreateMemo(lib, notebookId);
      if (!d) return;
      if (s.viewKind === 'tag' && s.viewTag) {
        try {
          const tagged = await AppService.SetMemoTags(lib, d.id, [s.viewTag]);
          if (tagged) d = tagged;
          void deps.loadTags();
        } catch (err) {
          deps.toast.show(errorMessage(err));
        }
      }
      if (s.searchQuery.trim()) {
        s.searchQuery = '';
        await deps.loadMemos();
      }
      // タグビューでタグ付けに失敗したメモは、この一覧には出さない。
      if (s.viewKind !== 'tag' || (d.tags ?? []).includes(s.viewTag)) {
        s.memos = [summaryOf(d), ...s.memos.filter((m) => m.id !== d.id)];
      }
      s.selectedMemoId = d.id;
      s.currentMemo = d;
      s.memoSeq.invalidate();
      s.memoLoading = false;
      s.focusTitleToken++;
      void deps.loadNotebooks();
    } catch (err) {
      deps.toast.show(errorMessage(err));
    }
  }

  async function duplicateMemo(id: string) {
    const lib = s.activeLibraryId;
    if (!lib) return;
    await deps.flush();
    try {
      const d = await AppService.DuplicateMemo(lib, id);
      if (!d) return;
      s.memos = [summaryOf(d), ...s.memos.filter((m) => m.id !== d.id)];
      s.selectedMemoId = d.id;
      s.currentMemo = d;
      s.memoSeq.invalidate();
      s.memoLoading = false;
      deps.toast.show('メモのコピーを作成しました');
      void deps.loadNotebooks();
      void deps.loadTags();
    } catch (err) {
      deps.toast.show(errorMessage(err));
    }
  }

  async function closeMobileEditor() {
    await deps.flush();
    s.memoSeq.invalidate();
    s.selectedMemoId = '';
    s.currentMemo = null;
    s.memoLoading = false;
  }

  function handleSaved(d: MemoDetail) {
    s.memos = s.memos.map((m) =>
      m.id === d.id
        ? { ...m, title: d.title, snippet: d.snippet, updatedAt: d.updatedAt, tags: d.tags ?? [] }
        : m,
    );
    // 自分の保存を「外部からの変更」と取り違えないよう、手元の値も揃える。
    if (s.currentMemo && s.currentMemo.id === d.id) s.currentMemo = d;
  }

  // エディタでタグを変えたとき。件数とサイドバーのタグ一覧を揃える。
  function handleTagsChanged(d: MemoDetail) {
    const nextTags = d.tags ?? [];
    s.memos = s.memos.map((m) =>
      m.id === d.id ? { ...m, tags: nextTags, updatedAt: d.updatedAt } : m,
    );
    if (s.currentMemo && s.currentMemo.id === d.id) {
      s.currentMemo = { ...s.currentMemo, tags: nextTags, updatedAt: d.updatedAt };
    }
    void deps.loadTags();
    // タグビューでは、タグを外したメモが消え、付け直したメモが戻るよう
    // 一覧を取り直す。検索中は検索結果をそのままにする。
    if (s.viewKind === 'tag' && !s.searchQuery.trim()) void deps.loadMemos();
  }

  async function handleTrash(id: string) {
    s.memoSeq.invalidate();
    s.memoLoading = false;
    const lib = s.activeLibraryId;
    try {
      await deps.flush();
      const trashName = await AppService.TrashMemo(lib, id);
      if (lib !== s.activeLibraryId) return;
      s.memos = s.memos.filter((m) => m.id !== id);
      s.memoLoading = false;
      if (s.selectedMemoId === id || s.currentMemo?.id === id) {
        s.selectedMemoId = '';
        s.currentMemo = null;
      }
      if (trashName) {
        deps.toast.show('メモをゴミ箱に移動しました', {
          label: '元に戻す',
          run: () => undoTrash(lib, trashName),
        });
      } else {
        deps.toast.show('メモをゴミ箱に移動しました');
      }
      void deps.loadNotebooks();
      void deps.loadTags();
    } catch (err) {
      deps.toast.show(errorMessage(err));
    }
  }

  async function undoTrash(lib: string, name: string) {
    try {
      const d = await AppService.RestoreTrash(lib, name);
      const msg = d?.title ? `「${d.title}」を元に戻しました` : 'メモを元に戻しました';
      if (lib !== s.activeLibraryId) {
        deps.toast.show(msg);
        return;
      }
      if (s.selectedTrashName === name) deps.closeMobileTrash();
      deps.toast.show(msg);
      await Promise.all([deps.loadNotebooks(), deps.loadCurrentView(), deps.loadTags()]);
    } catch (err) {
      if (lib === s.activeLibraryId) {
        deps.toast.show(errorMessage(err));
        void deps.loadNotebooks();
        await deps.loadCurrentView();
        void deps.loadTags();
      }
    }
  }

  return {
    selectMemo,
    newMemo,
    duplicateMemo,
    closeMobileEditor,
    handleSaved,
    handleTagsChanged,
    handleTrash,
  };
}
