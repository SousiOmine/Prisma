// メモ内検索の一致探し。エディタの文書（ProseMirror の Node）から検索語と
// 一致する範囲を、文書内の位置（from / to）で返す。表示は memoSearchHighlight.ts、
// 検索バーの状態は editorMemoSearch.svelte.ts が持つ。

import type { Node as ProseMirrorNode } from '@tiptap/pm/model';

export interface SearchMatch {
  from: number;
  to: number;
}

/** 正規表現で特別な意味を持つ文字を打ち消す。 */
function escapeRegExp(text: string): string {
  return text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
}

/** 1つのテキストブロック（段落・見出し・セル・コードブロック）の中の一致を返す。
 * 画像や改行（hardBreak）をまたぐ一致は作らない。 */
function matchesInBlock(node: ProseMirrorNode, blockPos: number, re: RegExp): SearchMatch[] {
  let text = '';
  // 文字ごとの文書内位置。テキスト以外のインライン要素は -1 を入れる。
  const positions: number[] = [];
  node.forEach((child, offset) => {
    if (child.isText && child.text) {
      const base = blockPos + 1 + offset;
      for (let i = 0; i < child.text.length; i++) {
        text += child.text[i];
        positions.push(base + i);
      }
    } else {
      text += '\u0000';
      positions.push(-1);
    }
  });
  const found: SearchMatch[] = [];
  re.lastIndex = 0;
  for (let m = re.exec(text); m; m = re.exec(text)) {
    const start = m.index;
    const end = start + m[0].length;
    let mapped = true;
    for (let i = start; i < end; i++) {
      if (positions[i] < 0) {
        mapped = false;
        break;
      }
    }
    if (mapped && end > start) found.push({ from: positions[start], to: positions[end - 1] + 1 });
  }
  return found;
}

/** 文書全体から検索語と一致する範囲を、文書の先頭から順に返す。
 * 大文字と小文字は区別しない。検索語が空なら何も返さない。 */
export function findMatches(doc: ProseMirrorNode, query: string): SearchMatch[] {
  if (!query) return [];
  const re = new RegExp(escapeRegExp(query), 'gi');
  const out: SearchMatch[] = [];
  doc.descendants((node, pos) => {
    if (!node.isTextblock) return true;
    out.push(...matchesInBlock(node, pos, re));
    return false;
  });
  return out;
}

/** 現在の一致から delta 個だけ先（負なら前）の一致番号を返す。端では反対の端へ回る。 */
export function stepMatch(current: number, total: number, delta: number): number {
  if (total <= 0) return -1;
  return (((current + delta) % total) + total) % total;
}
