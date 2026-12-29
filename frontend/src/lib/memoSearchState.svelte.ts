// メモ内検索の状態。検索バーの入力、一致の一覧と現在の番号を持ち、
// 強調表示とスクロールは editorMemoSearch.svelte.ts が受け持つ。

import type { Editor } from '@tiptap/core';
import { findMatches, stepMatch, type SearchMatch } from './memoSearch';

export interface MemoSearchDeps {
  getEditor: () => Editor | null;
}

/** 検索バーの値と番号。リアクティブにするため $state のオブジェクトにまとめる。 */
interface SearchCore {
  open: boolean;
  query: string;
  active: number;
  /** 本文が変わったことを知らせる番号。これが変わると一致を探し直す。 */
  version: number;
  /** 検索バーを開くたび、または開いているときに Ctrl+F を押すたびに増える。 */
  focusSeq: number;
}

export interface MemoSearchState {
  readonly open: boolean;
  readonly query: string;
  readonly total: number;
  readonly countText: string;
  readonly current: number;
  readonly focusSeq: number;
  setQuery(next: string): void;
  openBar(): void;
  step(delta: number): void;
  close(): void;
  reset(): void;
  docChanged(): void;
  clampActive(): void;
}

/** 検索を始めた位置（カーソル）より後ろにある最初の一致の番号。無ければ 0。 */
export function firstMatchFromSelection(editor: Editor, q: string): number {
  if (!q) return 0;
  const list = findMatches(editor.state.doc, q);
  const from = editor.state.selection.from;
  const index = list.findIndex((m) => m.from >= from);
  return index >= 0 ? index : 0;
}

function selectFromSelection(deps: MemoSearchDeps, core: SearchCore) {
  const e = deps.getEditor();
  core.active = e ? firstMatchFromSelection(e, core.query) : 0;
}

function resetCore(core: SearchCore) {
  core.open = false;
  core.query = '';
  core.active = 0;
}

// 検索バーを開く。前の検索語が残っていれば、カーソルより後ろの最初の一致から選び直す。
function openCore(deps: MemoSearchDeps, core: SearchCore) {
  if (!core.open && core.query) selectFromSelection(deps, core);
  core.open = true;
  core.focusSeq++;
}

export function createMemoSearchState(deps: MemoSearchDeps): MemoSearchState {
  const core = $state<SearchCore>({ open: false, query: '', active: 0, version: 0, focusSeq: 0 });

  const matches = $derived.by((): SearchMatch[] => {
    core.version;
    const e = deps.getEditor();
    if (!e || !core.open || !core.query) return [];
    return findMatches(e.state.doc, core.query);
  });
  const total = $derived(matches.length);
  // 本文が変わって一致が減ったときは、現在の番号を範囲に収める。
  const current = $derived(total > 0 ? Math.min(core.active, total - 1) : 0);
  const countText = $derived(core.query ? (total > 0 ? `${current + 1}/${total}` : '一致なし') : '');

  return {
    get open() { return core.open; },
    get query() { return core.query; },
    get total() { return total; },
    get countText() { return countText; },
    get current() { return current; },
    get focusSeq() { return core.focusSeq; },
    setQuery(next) {
      core.query = next;
      selectFromSelection(deps, core);
    },
    openBar() { openCore(deps, core); },
    step(delta) {
      if (total > 0) core.active = stepMatch(current, total, delta);
    },
    close() {
      if (!core.open) return;
      // 検索語は残し、次に開いたときに入力欄へ戻す。メモを移るときは reset() で消す。
      core.open = false;
      // フォーカスが検索バーの中にあるときだけ本文へ戻す。タイトル欄や
      // サイドバーから Esc を押したときは、そこのフォーカスを奪わない。
      if (document.activeElement?.closest('.memo-search')) deps.getEditor()?.commands.focus();
    },
    reset() {
      resetCore(core);
      // 次の描画を待たずに強調を消す（別のメモの本文に旧い検索語の強調を残さない）。
      deps.getEditor()?.commands.setMemoSearch('', 0);
    },
    docChanged() { core.version++; },
    clampActive() {
      if (core.active !== current) core.active = current;
    },
  };
}
