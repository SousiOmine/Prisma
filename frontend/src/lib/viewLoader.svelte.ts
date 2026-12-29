// ライブラリ・ビューの切り替えと、検索欄の入力。

import type { ViewKind } from './types';
import {
  loadCurrentView,
  loadMemos,
  loadNotebooks,
  loadTags,
  refreshLibrary,
  reloadFromExternalChange,
  type ViewLoaderDeps,
} from './viewData';
import type { WorkspaceState } from './workspaceState.svelte';

export type { ViewLoaderDeps } from './viewData';

/** 検索欄の入力から、一覧を読み直すまでの待ち時間（ミリ秒）。 */
const SEARCH_DELAY_MS = 150;

/** ビューを切り替えるときに捨てる、表示中の状態の指定。 */
export interface ViewResetOptions {
  kind?: ViewKind;
  notebookId?: string;
  clearMemos?: boolean;
  clearTrash?: boolean;
}

/** 検索欄の入力待ちタイマー。画面が外れるときに止める。 */
interface SearchDebounce {
  /** 待っている実行をやめて、新しく数え直す。 */
  schedule(): void;
  /** 待っている実行を取り消す。 */
  cancel(): void;
}

function createSearchDebounce(run: () => void): SearchDebounce {
  let timer: ReturnType<typeof setTimeout> | undefined;
  return {
    schedule() {
      clearTimeout(timer);
      timer = setTimeout(run, SEARCH_DELAY_MS);
    },
    cancel() {
      clearTimeout(timer);
    },
  };
}

// ライブラリやビューを切り替えるときの、表示中の状態をまとめて捨てる。
// 進行中の読み込みは番号札を進めて無効にし、後から届いた結果を捨てる。
function resetViewState(s: WorkspaceState, opts: ViewResetOptions = {}) {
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

/** 選んだビュー。ライブラリを伴う。 */
interface ViewSelection {
  libraryId: string;
  kind: ViewKind;
  notebookId: string;
  tag: string;
}

async function handleSelectView(
  s: WorkspaceState,
  deps: ViewLoaderDeps,
  search: SearchDebounce,
  sel: ViewSelection,
) {
  await deps.flush();
  search.cancel();
  s.notebookDeleteSeq.invalidate();
  s.mobileNavOpen = false;
  if (sel.libraryId !== s.activeLibraryId) {
    await switchLibrary(s, deps, sel);
    return;
  }
  await changeView(s, deps, sel);
}

// 別のライブラリへ移る。前のライブラリの表示は捨てて読み直す。
async function switchLibrary(s: WorkspaceState, deps: ViewLoaderDeps, sel: ViewSelection) {
  s.activeLibraryId = sel.libraryId;
  localStorage.setItem('prisma.lastLibrary', sel.libraryId);
  deps.toast.clear();
  resetViewState(s, { kind: sel.kind, notebookId: sel.notebookId, clearTrash: true });
  s.viewTag = sel.kind === 'tag' ? sel.tag : '';
  await refreshLibrary(s, deps);
}

// 同じライブラリの中でビューを切り替える。
async function changeView(s: WorkspaceState, deps: ViewLoaderDeps, sel: ViewSelection) {
  const nextTrash = sel.kind === 'trash';
  if (nextTrash) {
    clearOpenMemo(s);
    if (s.viewKind !== 'trash') deps.closeMobileTrash();
  } else if (s.viewKind === 'trash') {
    deps.closeMobileTrash();
  }
  s.viewKind = sel.kind;
  s.viewNotebookId = sel.notebookId;
  s.viewTag = sel.kind === 'tag' ? sel.tag : '';
  s.searchQuery = '';
  if (nextTrash) {
    await deps.loadTrash();
    return;
  }
  await loadMemos(s, deps);
}

// 開いているメモを閉じる。進行中の読み込みは番号札を進めて無効にする。
function clearOpenMemo(s: WorkspaceState) {
  s.memoSeq.invalidate();
  s.selectedMemoId = '';
  s.currentMemo = null;
  s.memoLoading = false;
}

export function createViewLoader(s: WorkspaceState, deps: ViewLoaderDeps) {
  // 検索欄の入力待ちタイマー。画面が外れるときに止める。
  const search = createSearchDebounce(() => void loadMemos(s, deps));

  function handleQuery(q: string) {
    s.searchQuery = q;
    search.schedule();
  }

  // 画面が外れるときに、検索の入力待ちタイマーを止める。
  function dispose() {
    search.cancel();
  }

  return {
    resetViewState: (opts?: ViewResetOptions) => resetViewState(s, opts),
    refreshLibrary: () => refreshLibrary(s, deps),
    reloadFromExternalChange: () => reloadFromExternalChange(s, deps),
    loadNotebooks: () => loadNotebooks(s, deps),
    loadTags: () => loadTags(s, deps),
    loadMemos: () => loadMemos(s, deps),
    loadCurrentView: () => loadCurrentView(s, deps),
    handleQuery,
    handleSelectView: (libraryId: string, kind: ViewKind, notebookId = '', tag = '') =>
      handleSelectView(s, deps, search, { libraryId, kind, notebookId, tag }),
    dispose,
  };
}
