// Screen-edge insets in device pixels. On Android the system bars and the
// soft keyboard both take space at the edges, so the bottom inset is the
// larger of the two.

export interface SafeInsets {
  top: number;
  bottom: number;
  left: number;
  right: number;
}

function px(value: unknown): number {
  const n = Number(value);
  return Number.isFinite(n) && n > 0 ? n : 0;
}

/** Reads the JSON string from AppService.SafeArea(). An empty or broken
 * string yields zeros. */
export function parseSafeArea(raw: string): SafeInsets {
  const zero: SafeInsets = { top: 0, bottom: 0, left: 0, right: 0 };
  if (!raw) return zero;
  try {
    const v = JSON.parse(raw) as Partial<Record<keyof SafeInsets, unknown>> | null;
    if (!v || typeof v !== 'object') return zero;
    return { top: px(v.top), bottom: px(v.bottom), left: px(v.left), right: px(v.right) };
  } catch {
    return zero;
  }
}

/** Bottom inset when a soft keyboard of the given height is showing. The
 * keyboard already covers the navigation bar, so take the larger value. */
export function bottomInset(systemBottom: number, keyboardHeight: number): number {
  return Math.max(px(systemBottom), px(keyboardHeight));
}

/** Reads the payload of the "common:keyboard" event ({visible, height} in
 * device px). Returns the height while the keyboard is visible, otherwise 0. */
export function keyboardHeightFromEvent(data: unknown): number {
  if (!data || typeof data !== 'object') return 0;
  const { visible, height } = data as { visible?: unknown; height?: unknown };
  if (visible !== true) return 0;
  return px(height);
}
