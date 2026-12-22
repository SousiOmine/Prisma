import type { NotebookInfo } from '../../bindings/github.com/SousiOmine/Prisma/internal/core/models';
import type { FlatNotebook } from './types';

/** ノートブックを親子順（深さ付き）の一列に並べる。 */
export function flattenNotebooks(list: NotebookInfo[]): FlatNotebook[] {
  const byParent = new Map<string, NotebookInfo[]>();
  for (const n of list) {
    const key = n.parentId ?? '';
    const arr = byParent.get(key);
    if (arr) arr.push(n);
    else byParent.set(key, [n]);
  }
  const cmp = (a: NotebookInfo, b: NotebookInfo) => a.sort - b.sort || a.name.localeCompare(b.name, 'ja');
  const out: FlatNotebook[] = [];
  const walk = (parent: string, depth: number) => {
    const kids = (byParent.get(parent) ?? []).sort(cmp);
    for (const k of kids) {
      out.push({ ...k, depth });
      walk(k.id, depth + 1);
    }
  };
  walk('', 0);
  return out;
}

/** 指定したノートブックと、その配下の ID をすべて集める。 */
export function notebookSubtreeIds(notebooks: NotebookInfo[], rootId: string): Set<string> {
  const ids = new Set<string>([rootId]);
  let changed = true;
  while (changed) {
    changed = false;
    for (const n of notebooks) {
      if (!ids.has(n.id) && ids.has(n.parentId ?? '')) {
        ids.add(n.id);
        changed = true;
      }
    }
  }
  return ids;
}
