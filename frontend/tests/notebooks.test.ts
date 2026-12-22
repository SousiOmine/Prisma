import { describe, expect, test } from 'bun:test';
import type { NotebookInfo } from '../bindings/github.com/SousiOmine/Prisma/internal/core/models';
import { flattenNotebooks, notebookSubtreeIds } from '../src/lib/notebooks';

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
});
