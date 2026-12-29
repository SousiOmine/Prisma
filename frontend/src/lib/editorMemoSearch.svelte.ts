// メモ内検索の状態（memoSearchState.svelte.ts）に、本文への強調表示の反映と
// 現在の一致へのスクロールを足したもの。EditorPane が1つ持つ。

import type { Editor } from '@tiptap/core';
import { createMemoSearchState, type MemoSearchState } from './memoSearchState.svelte';

export function createMemoSearch(deps: { getEditor: () => Editor | null }) {
  const state = createMemoSearchState(deps);

  // 検索語と現在の番号を本文の強調表示へ渡す。本文が変わったときも呼び直す。
  $effect(() => {
    const e = deps.getEditor();
    if (!e) return;
    e.commands.setMemoSearch(state.open ? state.query : '', state.current);
    state.clampActive();
  });

  // 現在の一致が変わったときだけ、エディタの見える位置へ送る。
  $effect(() => {
    const e = deps.getEditor();
    if (!e || !state.open || !state.query) return;
    state.current;
    e.view.dom
      .querySelector('.memo-search-match.is-active')
      ?.scrollIntoView({ block: 'center', inline: 'nearest' });
  });

  return state;
}

export type MemoSearch = MemoSearchState;
