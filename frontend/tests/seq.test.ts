import { describe, expect, test } from 'bun:test';
import { latest } from '../src/lib/seq';

describe('latest', () => {
  test('新しい番号だけが最新として扱われる', () => {
    const seq = latest();
    const first = seq.begin();
    expect(seq.isCurrent(first)).toBe(true);
    const second = seq.begin();
    expect(seq.isCurrent(first)).toBe(false);
    expect(seq.isCurrent(second)).toBe(true);
  });

  test('invalidate は取得済みの番号をすべて無効にする', () => {
    const seq = latest();
    const token = seq.begin();
    seq.invalidate();
    expect(seq.isCurrent(token)).toBe(false);
    const next = seq.begin();
    expect(next).toBeGreaterThan(token);
    expect(seq.isCurrent(next)).toBe(true);
  });

  test('peek は現在の番号を変えない', () => {
    const seq = latest();
    const token = seq.begin();
    expect(seq.peek()).toBe(token);
    expect(seq.isCurrent(token)).toBe(true);
  });
});
