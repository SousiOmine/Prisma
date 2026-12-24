// タグの入力と候補の処理。Go 側の core.cleanTags と同じ規則で並べる。

export const MAX_TAG_LENGTH = 50;
export const MAX_MEMO_TAGS = 50;
export const MAX_TAG_SUGGESTIONS = 8;

/** カンマ区切りの入力をタグごとに分ける。 */
export function splitTagInput(raw: string): string[] {
  return raw
    .split(/[,、]/)
    .map((part) => part.trim())
    .filter((part) => part !== '');
}

/** 前後の空白と先頭の # を除き、重複を落として名前順に並べる。 */
export function cleanTags(raw: string[]): string[] {
  const out: string[] = [];
  for (const item of raw) {
    let t = item.trim();
    t = t.replace(/^#+/, '').trim();
    if (!t) continue;
    if (out.includes(t)) continue;
    out.push(t);
  }
  return out.sort();
}

/** まだ付いていないタグから、入力に含まれるものを候補として返す。 */
export function tagSuggestions(options: string[], current: string[], query: string): string[] {
  const q = query.trim().replace(/^#+/, '').toLowerCase();
  const out: string[] = [];
  for (const name of options) {
    if (current.includes(name)) continue;
    if (q && !name.toLowerCase().includes(q)) continue;
    out.push(name);
    if (out.length >= MAX_TAG_SUGGESTIONS) break;
  }
  return out;
}

/** タグ名として使えない名前なら、その理由を日本語で返す。 */
export function tagNameError(name: string): string {
  if ([...name].length > MAX_TAG_LENGTH) return 'タグが長すぎます（50文字まで）';
  for (const ch of name) {
    const code = ch.codePointAt(0) ?? 0;
    if (code === 0xfffd || code < 0x20 || (code >= 0x7f && code <= 0x9f)) return 'タグに使えない文字が含まれています';
  }
  return '';
}

export function sameTags(a: string[] | null | undefined, b: string[] | null | undefined): boolean {
  const x = a ?? [];
  const y = b ?? [];
  if (x.length !== y.length) return false;
  for (let i = 0; i < x.length; i++) {
    if (x[i] !== y[i]) return false;
  }
  return true;
}
