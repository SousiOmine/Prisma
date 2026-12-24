// Small formatting helpers shared by the list and the editor.

/** ゴミ箱の「元の場所」。ノートブックの階層を読みやすく区切る。 */
export function formatOrigin(origin: string): string {
  return origin ? origin.split('/').join(' / ') : '未分類';
}

/** Turns a Go error or a JS Error into a single line for the UI. */
export function errorMessage(e: unknown): string {
  let message: string;
  if (typeof e === 'string') message = e;
  else if (e && typeof e === 'object' && 'message' in e) message = String((e as { message: unknown }).message);
  else message = String(e);
  return message
    .replace(/^Error:\s*/, '')
    .replace(/^Binding call failed:\s*/, '')
    .replace(/^Bound method returned an error:\s*/, '')
    .replace(/^vault:\s*/, '');
}

function toDate(iso: string): Date | null {
  if (!iso) return null;
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? null : d;
}

function startOfDay(d: Date): number {
  return new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();
}

/** Compact timestamp for a list row: time today, 昨日, month/day this year… */
export function formatListDate(iso: string): string {
  const d = toDate(iso);
  if (!d) return '';
  const now = new Date();
  const days = Math.round((startOfDay(now) - startOfDay(d)) / 86_400_000);
  if (days === 0) {
    return d.toLocaleTimeString('ja-JP', { hour: '2-digit', minute: '2-digit' });
  }
  if (days === 1) return '昨日';
  if (d.getFullYear() === now.getFullYear()) {
    return `${d.getMonth() + 1}月${d.getDate()}日`;
  }
  return `${d.getFullYear()}/${d.getMonth() + 1}/${d.getDate()}`;
}

/** Long timestamp shown above the editor. */
export function formatFullDate(iso: string): string {
  const d = toDate(iso);
  if (!d) return '';
  const now = new Date();
  const hhmm = d.toLocaleTimeString('ja-JP', { hour: '2-digit', minute: '2-digit' });
  if (startOfDay(d) === startOfDay(now)) return `今日 ${hhmm}`;
  if (d.getFullYear() === now.getFullYear()) {
    return `${d.getMonth() + 1}月${d.getDate()}日 ${hhmm}`;
  }
  return `${d.getFullYear()}年${d.getMonth() + 1}月${d.getDate()}日 ${hhmm}`;
}
