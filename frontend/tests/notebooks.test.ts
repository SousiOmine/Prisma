import { describe, expect, test } from 'bun:test';
import type { NotebookInfo } from '../bindings/github.com/SousiOmine/Prisma/internal/core/models';
import { flattenNotebooks, notebookSubtreeIds, visibleNotebooks } from '../src/lib/notebooks';

function notebook(id: string, name: string, parentId: string, sort: number): NotebookInfo {
  return { id, name, relPath: name, parentId, sort, implicit: false, memoCount: 0 };
}

describe('notebooks', () => {
  const rows: NotebookInfo[] = [
    notebook('b', 'B', '', 1),
    notebook('a', 'A', '', 0),
    notebook('a2', 'A2', 'a', 1),
    notebook('a1', 'A1', 'a', 0),
    notebook('a2x', 'A2X', 'a2', 0),
  ];

  test('親子順と sort で平坦化する', () => {
    const flat = flattenNotebooks(rows);
    expect(flat.map((n) => [n.id, n.depth])).toEqual([
      ['a', 0],
      ['a1', 1],
      ['a2', 1],
      ['a2x', 2],
      ['b', 0],
    ]);
  });

  test('サブツリーの ID をすべて集める', () => {
    const ids = notebookSubtreeIds(rows, 'a');
    expect([...ids].sort()).toEqual(['a', 'a1', 'a2', 'a2x']);
  });

  test('折りたたんだノートブックの配下だけを隠す', () => {
    const flat = flattenNotebooks(rows);
    expect(visibleNotebooks(flat, {}).map((n) => n.id)).toEqual(['a', 'a1', 'a2', 'a2x', 'b']);
    // 親を折りたたむと、その子孫だけが消え、別の親の子は残る。
    expect(visibleNotebooks(flat, { a: true }).map((n) => n.id)).toEqual(['a', 'b']);
    // 中間だけを折りたたむと、その配下だけが消える。
    expect(visibleNotebooks(flat, { a2: true }).map((n) => n.id)).toEqual(['a', 'a1', 'a2', 'b']);
    // 親と中間の両方を折りたたんでも結果は変わらない。
    expect(visibleNotebooks(flat, { a: true, a2: true }).map((n) => n.id)).toEqual(['a', 'b']);
  });
});
