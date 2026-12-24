// ライブラリ・ビューの切り替えと、一覧・ノートブック・タグの読み込み。

import { AppService } from '../../bindings/github.com/SousiOmine/Prisma';
import type { MemoDetail, MemoSummary, TagInfo } from '../../bindings/github.com/SousiOmine/Prisma/internal/core/models';
import { errorMessage } from './format';
import { sameTags } from './tags';
import type { createToast } from './toast.svelte';
import type { ViewKind } from './types';
import type { WorkspaceState } from './workspaceState.svelte';

export interface ViewLoaderDeps {
  toast: ReturnType<typeof createToast>;
  flush: () => Promise<void> | undefined;
  isDirty: () => boolean;
  applyExternal: (m: MemoDetail) => boolean;
  loadTrash: () => Promise<void>;
  closeMobileTrash: () => void;
}

export function createViewLoader(s: WorkspaceState, deps: ViewLoaderDeps) {
  // 検索欄の入力待ちタイマー。画面が外れるときに止める。
  let searchTimer: ReturnType<typeof setTimeout> | undefined;

  // ライブラリやビューを切り替えるときの、表示中の状態をまとめて捨てる。
  // 進行中の読み込みは番号札を進めて無効にし、後から届いた結果を捨てる。
  function resetViewState(
    opts: { kind?: ViewKind; notebookId?: string; clearMemos?: boolean; clearTrash?: boolean } = {},
  ) {
    s.viewKind = opts.kind ?? 'all';
    s.viewNotebookId = opts.notebookId ?? '';
    s.viewTag = '';
    s.tags = [];
    s.searchQuery = '';
    s.selectedMemoId = '';
    s.currentMemo = null;
    s.memoLoading = false;
    s.notebooks = [];
    if (opts.clearMemos) s.memos = [];
    if (opts.clearTrash) {
      s.trashEntries = [];
      s.selectedTrashName = '';
      s.currentTrash = null;
    }
    s.memoSeq.invalidate();
    s.listSeq.invalidate();
    s.listLoading = false;
    s.trashListSeq.invalidate();
    s.trashOpenSeq.invalidate();
    s.notebookDeleteSeq.invalidate();
    s.tagListSeq.invalidate();
    s.renameTarget = null;
    s.renameBusy = false;
    s.draggingMemo = null;
  }

  async function refreshLibrary() {
    const lib = s.activeLibraryId;
    if (!lib) return;
    try {
      const res = await AppService.RefreshLibrary(lib);
      if (res.errors?.length) console.warn('RefreshLibrary:', res.errors);
    } catch (err) {
      deps.toast.show(errorMessage(err));
    }
    if (lib !== s.activeLibraryId) return;
    await Promise.all([loadNotebooks(), loadCurrentView(), loadTags()]);
    await reloadCurrentMemoIfChanged();
  }

  // フォルダが外部で変わったときの反映。一覧とノートブックを取り直し、
  // 開いているメモは未編集のときだけ読み直す。
  async function reloadFromExternalChange() {
    const lib = s.activeLibraryId;
    if (!lib) return;
    await Promise.all([loadNotebooks(), loadCurrentView(), loadTags()]);
    if (lib !== s.activeLibraryId) return;
    if (s.viewKind === 'notebook' && !s.notebooks.some((n) => n.id === s.viewNotebookId)) {
      s.viewKind = 'all';
      s.viewNotebookId = '';
      await loadMemos();
    }
    await reloadCurrentMemoIfChanged();
  }

  async function reloadCurrentMemoIfChanged() {
    const lib = s.activeLibraryId;
    const id = s.selectedMemoId;
    if (!lib || !id || !s.currentMemo) return;
    const seq = s.memoSeq.peek();
    const curBefore = s.currentMemo;
    let d: MemoDetail | null;
    try {
      d = await AppService.GetMemo(lib, id);
    } catch (err) {
      if (!s.memoSeq.isCurrent(seq) || s.selectedMemoId !== id || lib !== s.activeLibraryId) return;
      if (deps.isDirty()) return;
      s.memoSeq.invalidate();
      s.selectedMemoId = '';
      s.currentMemo = null;
      s.memoLoading = false;
      deps.toast.show('開いていたメモが見つからなくなりました');
      return;
    }
    if (!d || !s.memoSeq.isCurrent(seq) || s.selectedMemoId !== id || lib !== s.activeLibraryId) return;
    // 待っている間に保存や別の再読込で currentMemo が入れ替わっていたら、
    // 古い読み取りは捨てる。updatedAt は秒単位なので同一秒の保存は検出できない。
    const cur = s.currentMemo;
    if (!cur || cur !== curBefore || cur.id !== d.id) return;
    if (
      cur.updatedAt === d.updatedAt &&
      cur.title === d.title &&
      cur.bodyHtml === d.bodyHtml &&
      sameTags(cur.tags, d.tags)
    )
      return;
    if (deps.applyExternal(d)) {
      s.currentMemo = d;
    } else if (deps.isDirty()) {
      deps.toast.show('別のウィンドウでこのメモが更新されました');
    }
  }

  async function loadNotebooks(): Promise<boolean> {
    const lib = s.activeLibraryId;
    if (!lib) {
      s.notebooks = [];
      return false;
    }
    try {
      const nbs = (await AppService.ListNotebooks(lib)) ?? [];
      if (lib === s.activeLibraryId) s.notebooks = nbs;
      return true;
    } catch (err) {
      deps.toast.show(errorMessage(err));
      return false;
    }
  }

  // サイドバーのタグ一覧。表示中のタグが無くなったら「すべてのメモ」に戻す。
  async function loadTags() {
    const lib = s.activeLibraryId;
    if (!lib) {
      s.tags = [];
      return;
    }
    const seq = s.tagListSeq.begin();
    let res: TagInfo[];
    try {
      res = (await AppService.ListTags(lib)) ?? [];
    } catch (err) {
      if (s.tagListSeq.isCurrent(seq) && lib === s.activeLibraryId) deps.toast.show(errorMessage(err));
      return;
    }
    if (!s.tagListSeq.isCurrent(seq) || lib !== s.activeLibraryId) return;
    s.tags = res;
    if (s.viewKind === 'tag' && !res.some((t) => t.name === s.viewTag)) {
      s.viewKind = 'all';
      s.viewTag = '';
      s.searchQuery = '';
      await loadMemos();
    }
  }

  async function loadMemos() {
    const lib = s.activeLibraryId;
    if (!lib) {
      s.memos = [];
      return;
    }
    const seq = s.listSeq.begin();
    s.listLoading = true;
    try {
      const q = s.searchQuery.trim();
      let res: MemoSummary[];
      if (q) {
        res = (await AppService.Search(lib, q, 100)) ?? [];
      } else {
        const filter =
          s.viewKind === 'notebook'
            ? { notebookId: s.viewNotebookId, unfiled: false, includeSub: true, tag: '' }
            : s.viewKind === 'unfiled'
              ? { notebookId: '', unfiled: true, includeSub: false, tag: '' }
              : s.viewKind === 'tag'
                ? { notebookId: '', unfiled: false, includeSub: false, tag: s.viewTag }
                : { notebookId: '', unfiled: false, includeSub: false, tag: '' };
        res = (await AppService.ListMemos(lib, filter)) ?? [];
      }
      if (s.listSeq.isCurrent(seq)) s.memos = res;
    } catch (err) {
      if (s.listSeq.isCurrent(seq)) deps.toast.show(errorMessage(err));
    } finally {
      if (s.listSeq.isCurrent(seq)) s.listLoading = false;
    }
  }

  async function loadCurrentView() {
    if (s.viewKind === 'trash') {
      await deps.loadTrash();
    } else {
      await loadMemos();
    }
  }

  function handleQuery(q: string) {
    s.searchQuery = q;
    clearTimeout(searchTimer);
    searchTimer = setTimeout(() => {
      void loadMemos();
    }, 150);
  }

  async function handleSelectView(libraryId: string, kind: ViewKind, notebookId = '', tag = '') {
    await deps.flush();
    clearTimeout(searchTimer);
    s.notebookDeleteSeq.invalidate();
    s.mobileNavOpen = false;
    if (libraryId !== s.activeLibraryId) {
      s.activeLibraryId = libraryId;
      localStorage.setItem('prisma.lastLibrary', libraryId);
      deps.toast.clear();
      resetViewState({ kind, notebookId, clearTrash: true });
      s.viewTag = kind === 'tag' ? tag : '';
      await refreshLibrary();
      return;
    }
    const nextTrash = kind === 'trash';
    if (nextTrash) {
      s.memoSeq.invalidate();
      s.selectedMemoId = '';
      s.currentMemo = null;
      s.memoLoading = false;
      if (s.viewKind !== 'trash') deps.closeMobileTrash();
    } else if (s.viewKind === 'trash') {
      deps.closeMobileTrash();
    }
    s.viewKind = kind;
    s.viewNotebookId = notebookId;
    s.viewTag = kind === 'tag' ? tag : '';
    s.searchQuery = '';
    if (nextTrash) {
      await deps.loadTrash();
    } else {
      await loadMemos();
    }
  }

  // 画面が外れるときに、検索の入力待ちタイマーを止める。
  function dispose() {
    clearTimeout(searchTimer);
  }

  return {
    resetViewState,
    refreshLibrary,
    reloadFromExternalChange,
    loadNotebooks,
    loadTags,
    loadMemos,
    loadCurrentView,
    handleQuery,
    handleSelectView,
    dispose,
  };
}
