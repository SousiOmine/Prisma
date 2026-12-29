// ビューのデータ読み込み。ノートブック・タグ・メモ一覧と、開いているメモの再読込。

import { AppService } from '../../bindings/github.com/SousiOmine/Prisma';
import type {
  ListFilter,
  MemoDetail,
  MemoSummary,
  TagInfo,
} from '../../bindings/github.com/SousiOmine/Prisma/internal/core/models';
import { errorMessage } from './format';
import { sameTags } from './tags';
import type { createToast } from './toast.svelte';
import type { ViewKind } from './types';
import type { WorkspaceState } from './workspaceState.svelte';

/** 読み込みを呼び出す側から渡す操作。 */
export interface ViewLoaderDeps {
  toast: ReturnType<typeof createToast>;
  flush: () => Promise<void> | undefined;
  isDirty: () => boolean;
  applyExternal: (m: MemoDetail) => boolean;
  loadTrash: () => Promise<void>;
  closeMobileTrash: () => void;
}

/** 検索で取る結果の上限。 */
const SEARCH_LIMIT = 100;

/** ビューの種類ごとの、一覧の絞り込みの組み立て。trash は一覧を使わないので既定と同じにする。 */
const LIST_FILTERS: Record<ViewKind, (s: WorkspaceState) => ListFilter> = {
  all: emptyFilter,
  notebook: (s) => ({ notebookId: s.viewNotebookId, unfiled: false, includeSub: true, tag: '' }),
  unfiled: () => ({ notebookId: '', unfiled: true, includeSub: false, tag: '' }),
  tag: (s) => ({ notebookId: '', unfiled: false, includeSub: false, tag: s.viewTag }),
  trash: emptyFilter,
};

/** 絞り込みなし。 */
function emptyFilter(): ListFilter {
  return { notebookId: '', unfiled: false, includeSub: false, tag: '' };
}

/** 表示中のビューに合わせた一覧の絞り込み。 */
function buildMemoFilter(s: WorkspaceState): ListFilter {
  return LIST_FILTERS[s.viewKind](s);
}

export async function refreshLibrary(s: WorkspaceState, deps: ViewLoaderDeps) {
  const lib = s.activeLibraryId;
  if (!lib) return;
  try {
    const res = await AppService.RefreshLibrary(lib);
    if (res.errors?.length) console.warn('RefreshLibrary:', res.errors);
  } catch (err) {
    deps.toast.show(errorMessage(err));
  }
  if (lib !== s.activeLibraryId) return;
  await Promise.all([loadNotebooks(s, deps), loadCurrentView(s, deps), loadTags(s, deps)]);
  await reloadCurrentMemoIfChanged(s, deps);
}

// フォルダが外部で変わったときの反映。一覧とノートブックを取り直し、
// 開いているメモは未編集のときだけ読み直す。
export async function reloadFromExternalChange(s: WorkspaceState, deps: ViewLoaderDeps) {
  const lib = s.activeLibraryId;
  if (!lib) return;
  await Promise.all([loadNotebooks(s, deps), loadCurrentView(s, deps), loadTags(s, deps)]);
  if (lib !== s.activeLibraryId) return;
  if (isViewingMissingNotebook(s)) {
    s.viewKind = 'all';
    s.viewNotebookId = '';
    await loadMemos(s, deps);
  }
  await reloadCurrentMemoIfChanged(s, deps);
}

/** 表示中のノートブックが外から消えたか、移動して一覧に無いか。 */
function isViewingMissingNotebook(s: WorkspaceState): boolean {
  if (s.viewKind !== 'notebook') return false;
  return !s.notebooks.some((n) => n.id === s.viewNotebookId);
}

/** 一覧の読み込み。検索語があれば検索、無ければ表示中のビューの一覧を取る。 */
async function fetchMemoList(lib: string, s: WorkspaceState): Promise<MemoSummary[]> {
  const q = s.searchQuery.trim();
  if (q) return (await AppService.Search(lib, q, SEARCH_LIMIT)) ?? [];
  return (await AppService.ListMemos(lib, buildMemoFilter(s))) ?? [];
}

export async function loadNotebooks(s: WorkspaceState, deps: ViewLoaderDeps): Promise<boolean> {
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
export async function loadTags(s: WorkspaceState, deps: ViewLoaderDeps) {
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
  if (!isViewingMissingTag(s, res)) return;
  s.viewKind = 'all';
  s.viewTag = '';
  s.searchQuery = '';
  await loadMemos(s, deps);
}

/** 表示中のタグが一覧から消えたか。 */
function isViewingMissingTag(s: WorkspaceState, tags: TagInfo[]): boolean {
  if (s.viewKind !== 'tag') return false;
  return !tags.some((t) => t.name === s.viewTag);
}

export async function loadMemos(s: WorkspaceState, deps: ViewLoaderDeps) {
  const lib = s.activeLibraryId;
  if (!lib) {
    s.memos = [];
    return;
  }
  const seq = s.listSeq.begin();
  s.listLoading = true;
  try {
    const res = await fetchMemoList(lib, s);
    if (s.listSeq.isCurrent(seq)) s.memos = res;
  } catch (err) {
    if (s.listSeq.isCurrent(seq)) deps.toast.show(errorMessage(err));
  } finally {
    if (s.listSeq.isCurrent(seq)) s.listLoading = false;
  }
}

export async function loadCurrentView(s: WorkspaceState, deps: ViewLoaderDeps) {
  if (s.viewKind === 'trash') {
    await deps.loadTrash();
    return;
  }
  await loadMemos(s, deps);
}

/** 開いているメモの読み直しを始めたときの控え。 */
interface MemoReload {
  lib: string;
  id: string;
  seq: number;
}

// 開いているメモの中身が変わっていれば読み直す。
async function reloadCurrentMemoIfChanged(s: WorkspaceState, deps: ViewLoaderDeps) {
  const lib = s.activeLibraryId;
  const id = s.selectedMemoId;
  if (!lib || !id || !s.currentMemo) return;
  const req: MemoReload = { lib, id, seq: s.memoSeq.peek() };
  const curBefore = s.currentMemo;
  let d: MemoDetail | null;
  try {
    d = await AppService.GetMemo(lib, id);
  } catch {
    reportMissingMemo(s, deps, req);
    return;
  }
  if (!d || isStaleReload(s, req)) return;
  applyExternalMemo(s, deps, curBefore, d);
}

/** 読み直しの結果が古くなったか。別のメモへ移った・ライブラリが変わった・番号札が進んだ。 */
function isStaleReload(s: WorkspaceState, req: MemoReload): boolean {
  if (!s.memoSeq.isCurrent(req.seq)) return true;
  if (s.selectedMemoId !== req.id) return true;
  return req.lib !== s.activeLibraryId;
}

// 読み直したら見つからなかったとき。編集していなければ開いているメモを閉じる。
function reportMissingMemo(s: WorkspaceState, deps: ViewLoaderDeps, req: MemoReload) {
  if (isStaleReload(s, req)) return;
  if (deps.isDirty()) return;
  s.memoSeq.invalidate();
  s.selectedMemoId = '';
  s.currentMemo = null;
  s.memoLoading = false;
  deps.toast.show('開いていたメモが見つからなくなりました');
}

// 読み直したメモを画面に反映する。未編集なら差し替え、編集中なら知らせるだけにする。
function applyExternalMemo(
  s: WorkspaceState,
  deps: ViewLoaderDeps,
  curBefore: MemoDetail,
  d: MemoDetail,
) {
  // 待っている間に保存や別の再読込で currentMemo が入れ替わっていたら、
  // 古い読み取りは捨てる。updatedAt は秒単位なので同一秒の保存は検出できない。
  const cur = s.currentMemo;
  if (!cur || cur !== curBefore || cur.id !== d.id) return;
  if (!hasExternalChange(cur, d)) return;
  if (deps.applyExternal(d)) {
    s.currentMemo = d;
    return;
  }
  if (deps.isDirty()) deps.toast.show('別のウィンドウでこのメモが更新されました');
}

/** 読み直したメモの中身が、画面のメモと変わっているか。 */
function hasExternalChange(cur: MemoDetail, d: MemoDetail): boolean {
  if (cur.updatedAt !== d.updatedAt) return true;
  if (cur.title !== d.title) return true;
  if (cur.bodyHtml !== d.bodyHtml) return true;
  return !sameTags(cur.tags, d.tags);
}
