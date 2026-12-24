// Device-local appearance: theme selection and accent colour.
// applyAppearance() writes the resolved values to CSS custom properties on
// <html>; the stylesheet only carries the default (light) values.

import { bottomInset, parseSafeArea, type SafeInsets } from './safeArea';

export const DEFAULT_ACCENT = '#d64050';

export interface AppearanceValue {
  theme: string;
  accent: string;
}

export interface AccentChoice {
  name: string;
  color: string;
}

export const ACCENT_CHOICES: AccentChoice[] = [
  { name: '赤', color: '#d64050' },
  { name: 'オレンジ', color: '#d9732b' },
  { name: '緑', color: '#2f8f5b' },
  { name: '青', color: '#3b6fd4' },
  { name: '紫', color: '#7a5bc7' },
  { name: 'ピンク', color: '#c94f7c' },
];

type RGB = [number, number, number];

const BLACK: RGB = [0, 0, 0];
const WHITE: RGB = [255, 255, 255];
const DARK_BG: RGB = [30, 30, 33];

function parseHex(hex: string): RGB {
  const m = /^#?([0-9a-f]{6})$/i.exec(hex.trim());
  const n = m ? parseInt(m[1], 16) : parseInt(DEFAULT_ACCENT.slice(1), 16);
  return [(n >> 16) & 255, (n >> 8) & 255, n & 255];
}

function toHex([r, g, b]: RGB): string {
  const h = (v: number) =>
    Math.max(0, Math.min(255, Math.round(v)))
      .toString(16)
      .padStart(2, '0');
  return `#${h(r)}${h(g)}${h(b)}`;
}

// shareA は a の混ざる割合。
function mix(a: RGB, b: RGB, shareA: number): string {
  return toHex([a[0] * shareA + b[0] * (1 - shareA), a[1] * shareA + b[1] * (1 - shareA), a[2] * shareA + b[2] * (1 - shareA)]);
}

interface Palette {
  hover: string;
  active: string;
  soft: string;
  softStrong: string;
  ink: string;
}

function palette(accent: string, dark: boolean): Palette {
  const a = parseHex(accent);
  if (!dark) {
    if (accent.toLowerCase() === DEFAULT_ACCENT) {
      // 既定色はデザイン済みの値をそのまま使う。
      return { hover: '#c53647', active: '#b02c3c', soft: '#fbeaed', softStrong: '#f5d3d8', ink: '#a22a3a' };
    }
    return {
      hover: mix(a, BLACK, 0.91),
      active: mix(a, BLACK, 0.84),
      soft: mix(a, WHITE, 0.115),
      softStrong: mix(a, WHITE, 0.25),
      ink: mix(a, BLACK, 0.76),
    };
  }
  return {
    hover: mix(a, WHITE, 0.9),
    active: mix(a, WHITE, 0.82),
    soft: mix(a, DARK_BG, 0.22),
    softStrong: mix(a, DARK_BG, 0.36),
    ink: mix(a, WHITE, 0.65),
  };
}

const darkQuery = window.matchMedia('(prefers-color-scheme: dark)');

let lastDark: boolean | null = null;
let lastAccent = '';
let themeTimer: ReturnType<typeof setTimeout> | undefined;

/** Resolves the theme to light or dark, following the OS when asked. */
export function resolvedDark(theme: string): boolean {
  if (theme === 'dark') return true;
  if (theme === 'light') return false;
  return darkQuery.matches;
}

/** Writes the theme and accent colour to the document. Changing the theme or
 * accent fades colours for a moment so the switch does not flash. */
export function applyAppearance(appearance: AppearanceValue): void {
  const root = document.documentElement;
  const dark = resolvedDark(appearance.theme);
  const accent = /^#[0-9a-f]{6}$/i.test(appearance.accent) ? appearance.accent : DEFAULT_ACCENT;
  if (lastDark !== null && (lastDark !== dark || lastAccent !== accent.toLowerCase())) {
    root.classList.add('theme-transition');
    clearTimeout(themeTimer);
    themeTimer = setTimeout(() => root.classList.remove('theme-transition'), 320);
  }
  lastDark = dark;
  lastAccent = accent.toLowerCase();
  root.dataset.theme = dark ? 'dark' : 'light';
  const p = palette(accent, dark);
  const style = root.style;
  style.setProperty('--accent', accent);
  style.setProperty('--accent-hover', p.hover);
  style.setProperty('--accent-active', p.active);
  style.setProperty('--accent-soft', p.soft);
  style.setProperty('--accent-soft-strong', p.softStrong);
  style.setProperty('--accent-ink', p.ink);
  // 選択行の背景もアクセント色に合わせる。
  style.setProperty('--bg-active', p.soft);
}

/** Calls back when the OS colour scheme changes; returns an unsubscribe. */
export function watchSystemTheme(handler: () => void): () => void {
  darkQuery.addEventListener('change', handler);
  return () => darkQuery.removeEventListener('change', handler);
}

let safeInsets: SafeInsets = { top: 0, bottom: 0, left: 0, right: 0 };
let keyboardHeight = 0;

/** Applies the system-bar insets from AppService.SafeArea() to CSS variables.
 * The native side reports device pixels; CSS pixels are device pixels divided
 * by the device pixel ratio. An empty string means no insets. */
export function applySafeArea(raw: string): void {
  safeInsets = parseSafeArea(raw);
  writeSafeArea();
}

/** Applies the soft keyboard height reported by the native side (device px).
 * The bottom padding becomes the larger of the navigation bar and the keyboard
 * so the bottom of the UI stays above the keyboard. A height of 0 means the
 * keyboard is hidden. */
export function applyKeyboardInset(heightPx: number): void {
  keyboardHeight = Math.max(0, Number(heightPx) || 0);
  writeSafeArea();
}

function writeSafeArea(): void {
  const style = document.documentElement.style;
  const dpr = window.devicePixelRatio || 1;
  const toCss = (v: number) => `${v / dpr}px`;
  style.setProperty('--safe-top', toCss(safeInsets.top));
  style.setProperty('--safe-bottom', toCss(bottomInset(safeInsets.bottom, keyboardHeight)));
  style.setProperty('--safe-left', toCss(safeInsets.left));
  style.setProperty('--safe-right', toCss(safeInsets.right));
}
