import { describe, expect, test } from 'bun:test';

const css = new Map<string, string>();
const fakeWindow = {
  devicePixelRatio: 2,
  matchMedia: () => ({
    matches: false,
    addEventListener: () => {},
    removeEventListener: () => {},
  }),
};
const fakeDocument = {
  documentElement: {
    style: { setProperty: (name: string, value: string) => css.set(name, value) },
  },
};
Object.assign(globalThis, { window: fakeWindow, document: fakeDocument });

const { applyKeyboardInset, applySafeArea } = await import('../src/lib/appearance');

const SYSTEM = '{"top":72,"bottom":48,"left":0,"right":24}';

describe('画面端の余白をCSS変数に反映する', () => {
  test('システムバーの余白を物理ピクセルからCSSピクセルに直す', () => {
    applyKeyboardInset(0);
    applySafeArea(SYSTEM);
    expect(css.get('--safe-top')).toBe('36px');
    expect(css.get('--safe-bottom')).toBe('24px');
    expect(css.get('--safe-left')).toBe('0px');
    expect(css.get('--safe-right')).toBe('12px');
  });

  test('キーボードが開くと画面下の余白がキーボードの高さになる', () => {
    applyKeyboardInset(0);
    applySafeArea(SYSTEM);
    applyKeyboardInset(300);
    expect(css.get('--safe-bottom')).toBe('150px');
  });

  test('キーボードの表示中に余白を読み直してもキーボードの高さを保つ', () => {
    applyKeyboardInset(0);
    applySafeArea(SYSTEM);
    applyKeyboardInset(300);
    applySafeArea(SYSTEM);
    expect(css.get('--safe-bottom')).toBe('150px');
  });

  test('キーボードが閉じるとシステムバーの余白に戻る', () => {
    applyKeyboardInset(0);
    applySafeArea(SYSTEM);
    applyKeyboardInset(300);
    applyKeyboardInset(0);
    expect(css.get('--safe-bottom')).toBe('24px');
  });

  test('キーボードがシステムバーより低いときはシステムバーの余白を使う', () => {
    applyKeyboardInset(0);
    applySafeArea(SYSTEM);
    applyKeyboardInset(30);
    expect(css.get('--safe-bottom')).toBe('24px');
  });
});
