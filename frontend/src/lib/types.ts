import type { MemoDetail, NotebookInfo } from '../../bindings/github.com/SousiOmine/Prisma/internal/core/models';

export type ViewKind = 'all' | 'notebook' | 'unfiled' | 'tag' | 'trash';
export type FlatNotebook = NotebookInfo & { depth: number };

/** A list row built locally from a fresh detail (right after creating). */
export function summaryOf(d: MemoDetail) {
  return {
    id: d.id,
    libraryId: d.libraryId,
    notebookId: d.notebookId,
    title: d.title,
    snippet: d.snippet,
    tags: d.tags ?? [],
    createdAt: d.createdAt,
    updatedAt: d.updatedAt,
  };
}
