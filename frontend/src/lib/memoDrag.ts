// メモ一覧の行をノートブックへドラッグ&ドロップで移動するときの決まり。

export const MEMO_DRAG_MIME = 'application/x-prisma-memo-id';
/** 「未分類」へ落とすときの、サイドバー内だけで使う目印。 */
export const UNFILED_DROP_TARGET = '__unfiled__';
/** 「ごみ箱」へ落とすときの、サイドバー内だけで使う目印。 */
export const TRASH_DROP_TARGET = '__trash__';

export interface DraggingMemo {
  id: string;
  /** ドラッグ中のメモが今あるノートブック。未分類なら空文字。 */
  notebookId: string;
}

/** ドラッグ中のメモを、指定したノートブックへ移動できるか。同じ場所へは移動しない。 */
export function canDropMemoOn(dragging: DraggingMemo | null, targetNotebookId: string): boolean {
  return dragging !== null && dragging.notebookId !== targetNotebookId;
}

/** サイドバーのドロップ先へ落とせるか。ごみ箱へは常に、ノートブックへは同じ場所以外なら落とせる。 */
export function canDropMemoOnZone(dragging: DraggingMemo | null, zone: string): boolean {
  if (!dragging) return false;
  if (zone === TRASH_DROP_TARGET) return true;
  return canDropMemoOn(dragging, zone);
}

/** DataTransfer にメモのドラッグ用の型が含まれるか。ファイルや文字列のドラッグと区別する。 */
export function isMemoDragType(types: Iterable<string> | null | undefined): boolean {
  if (!types) return false;
  for (const t of Array.from(types)) {
    if (t.toLowerCase() === MEMO_DRAG_MIME) return true;
  }
  return false;
}
