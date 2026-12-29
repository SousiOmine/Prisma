// メモ内検索の一致を本文の中で強調する Tiptap 拡張。検索語と現在の一致番号は
// setMemoSearch コマンドで受け取り、本文が変わったら一致を探し直す。

import { Extension } from '@tiptap/core';
import type { Node as ProseMirrorNode } from '@tiptap/pm/model';
import { Plugin, PluginKey } from '@tiptap/pm/state';
import { Decoration, DecorationSet } from '@tiptap/pm/view';
import { findMatches } from './memoSearch';

interface SearchState {
  query: string;
  active: number;
  decorations: DecorationSet;
}

interface SearchMeta {
  query: string;
  active: number;
}

export const memoSearchKey = new PluginKey<SearchState>('memoSearchHighlight');

declare module '@tiptap/core' {
  interface Commands<ReturnType> {
    memoSearchHighlight: {
      /** 検索語と現在の一致番号を強調表示に反映する。空の検索語で強調を消す。 */
      setMemoSearch: (query: string, active: number) => ReturnType;
    };
  }
}

const emptyState: SearchState = { query: '', active: 0, decorations: DecorationSet.empty };

function buildState(doc: ProseMirrorNode, query: string, active: number): SearchState {
  if (!query) return emptyState;
  const matches = findMatches(doc, query);
  // 本文が変わって一致が減っても、強調する番号は範囲内に収める。
  const current = matches.length > 0 ? Math.min(Math.max(active, 0), matches.length - 1) : 0;
  const decorations = matches.map((m, i) =>
    Decoration.inline(m.from, m.to, { class: i === current ? 'memo-search-match is-active' : 'memo-search-match' }),
  );
  return { query, active, decorations: DecorationSet.create(doc, decorations) };
}

export const MemoSearchHighlight = Extension.create({
  name: 'memoSearchHighlight',

  addCommands() {
    return {
      setMemoSearch:
        (query, active) =>
        ({ tr, dispatch }) => {
          if (dispatch) tr.setMeta(memoSearchKey, { query, active } satisfies SearchMeta);
          return true;
        },
    };
  },

  addProseMirrorPlugins() {
    return [
      new Plugin<SearchState>({
        key: memoSearchKey,
        state: {
          init: () => emptyState,
          apply(tr, prev, _old, next) {
            const meta = tr.getMeta(memoSearchKey) as SearchMeta | undefined;
            if (meta) return buildState(next.doc, meta.query, meta.active);
            if (tr.docChanged) return buildState(next.doc, prev.query, prev.active);
            return prev;
          },
        },
        props: {
          decorations: (state) => memoSearchKey.getState(state)?.decorations ?? null,
        },
      }),
    ];
  },
});
