import { describe, expect, test } from 'bun:test';
import { MEMO_DRAG_MIME, canDropMemoOn, isMemoDragType } from '../src/lib/memoDrag';

describe('canDropMemoOn', () => {
  const dragging = { id: 'memo-1', notebookId: 'nb-a' };

  test('別のノートブックへは落とせる', () => {
    expect(canDropMemoOn(dragging, 'nb-b')).toBe(true);
    expect(canDropMemoOn(dragging, '')).toBe(true);
  });

  test('今あるノートブックと同じ場所へは落とせない', () => {
    expect(canDropMemoOn(dragging, 'nb-a')).toBe(false);
  });

  test('未分類のメモは未分類へ落とせず、ノートブックへは落とせる', () => {
    const unfiled = { id: 'memo-2', notebookId: '' };
    expect(canDropMemoOn(unfiled, '')).toBe(false);
    expect(canDropMemoOn(unfiled, 'nb-a')).toBe(true);
  });

  test('ドラッグ中のメモが無ければ落とせない', () => {
    expect(canDropMemoOn(null, 'nb-a')).toBe(false);
    expect(canDropMemoOn(null, '')).toBe(false);
  });
});

describe('isMemoDragType', () => {
  test('メモのドラッグ用の型が含まれていれば true', () => {
    expect(isMemoDragType([MEMO_DRAG_MIME])).toBe(true);
    expect(isMemoDragType(['text/plain', MEMO_DRAG_MIME.toUpperCase()])).toBe(true);
  });

  test('ファイルや文字列だけのドラッグは false', () => {
    expect(isMemoDragType(['Files'])).toBe(false);
    expect(isMemoDragType(['text/plain', 'text/html'])).toBe(false);
    expect(isMemoDragType([])).toBe(false);
    expect(isMemoDragType(null)).toBe(false);
    expect(isMemoDragType(undefined)).toBe(false);
  });
});
