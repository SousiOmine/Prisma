import { describe, expect, test } from 'bun:test';
import { bottomInset, keyboardHeightFromEvent, parseSafeArea } from '../src/lib/safeArea';

describe('parseSafeArea', () => {
  test('システムバーの余白を読む', () => {
    expect(parseSafeArea('{"top":72,"bottom":48,"left":0,"right":24}')).toEqual({
      top: 72,
      bottom: 48,
      left: 0,
      right: 24,
    });
  });

  test('空や壊れた文字列は0になる', () => {
    const zero = { top: 0, bottom: 0, left: 0, right: 0 };
    expect(parseSafeArea('')).toEqual(zero);
    expect(parseSafeArea('not json')).toEqual(zero);
    expect(parseSafeArea('null')).toEqual(zero);
  });

  test('負の値と数値でない値は0になる', () => {
    expect(parseSafeArea('{"top":-10,"bottom":"x","left":null}')).toEqual({
      top: 0,
      bottom: 0,
      left: 0,
      right: 0,
    });
  });
});

describe('bottomInset', () => {
  test('キーボードが無いときはシステムバーの余白', () => {
    expect(bottomInset(48, 0)).toBe(48);
  });

  test('キーボードが開いたらキーボードの高さを使う', () => {
    expect(bottomInset(48, 300)).toBe(300);
  });

  test('キーボードがナビゲーションバーより低いときはシステムバーの余白を残す', () => {
    expect(bottomInset(48, 30)).toBe(48);
  });
});

describe('keyboardHeightFromEvent', () => {
  test('表示中のキーボードの高さを返す', () => {
    expect(keyboardHeightFromEvent({ visible: true, height: 300 })).toBe(300);
  });

  test('非表示や高さ0なら0', () => {
    expect(keyboardHeightFromEvent({ visible: false, height: 300 })).toBe(0);
    expect(keyboardHeightFromEvent({ visible: true, height: 0 })).toBe(0);
  });

  test('欠けた値や数値でない高さは0', () => {
    expect(keyboardHeightFromEvent(null)).toBe(0);
    expect(keyboardHeightFromEvent({ visible: true })).toBe(0);
    expect(keyboardHeightFromEvent({ visible: true, height: 'x' })).toBe(0);
    expect(keyboardHeightFromEvent({ visible: true, height: -20 })).toBe(0);
    expect(keyboardHeightFromEvent({ height: 300 })).toBe(0);
  });
});
