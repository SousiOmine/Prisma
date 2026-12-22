// エディタへの画像の貼り付け・ドロップ・ファイル選択で共有する処理。

/** 受け付ける画像の MIME タイプ。Go 側の core.memoImageExt と揃える。 */
export const IMAGE_MIME_TYPES = ['image/png', 'image/jpeg', 'image/gif', 'image/webp', 'image/bmp'];

/** 画像1枚の上限バイト数。Go 側の core.MaxMemoImageBytes と揃える。 */
export const MAX_IMAGE_BYTES = 20 * 1024 * 1024;

/** <input type="file"> の accept 属性。 */
export const IMAGE_ACCEPT = IMAGE_MIME_TYPES.join(',');

export const UNSUPPORTED_IMAGE_MESSAGE = 'PNG・JPEG・GIF・WebP・BMPの画像に対応しています';

/** テストで差し替えられるよう、必要な項目だけを構造として受ける。 */
export interface ClipboardLike {
  items?: ArrayLike<{ kind: string; type: string; getAsFile(): File | null }>;
  files?: ArrayLike<{ type: string }>;
  getData?: (format: string) => string;
}

export interface ClipboardImages {
  files: File[];
  /** 画像だが対応していない形式の MIME タイプ。 */
  unsupported: string[];
}

export function isSupportedImageType(type: string): boolean {
  return IMAGE_MIME_TYPES.includes(type.toLowerCase());
}

/**
 * ファイル選択やドロップで受け取ったファイルのうち、画像として扱えるものを返す。
 * 種類が分からないファイルは Go 側の判定に任せて残す。
 */
export function selectImageFiles<T extends { type: string }>(list: ArrayLike<T>): T[] {
  const out: T[] = [];
  for (let i = 0; i < list.length; i++) {
    const f = list[i];
    if (f.type === '' || isSupportedImageType(f.type)) out.push(f);
  }
  return out;
}

/**
 * クリップボードの内容から画像ファイルを取り出す。
 * 文章も一緒に入っているときは文章の貼り付けを邪魔しないよう空を返す。
 * macOS では装飾付きテキストのコピーにも画像が添えられるため。
 */
export function clipboardImageFiles(clipboard: ClipboardLike | null): ClipboardImages {
  const empty: ClipboardImages = { files: [], unsupported: [] };
  if (!clipboard) return empty;
  const text = clipboard.getData?.('text/plain') ?? '';
  if (text.trim() !== '') return empty;

  const files: File[] = [];
  const unsupported: string[] = [];
  const items = clipboard.items;
  if (items && items.length > 0) {
    for (let i = 0; i < items.length; i++) {
      const item = items[i];
      if (item.kind !== 'file' || !item.type.toLowerCase().startsWith('image/')) continue;
      if (!isSupportedImageType(item.type)) {
        if (!unsupported.includes(item.type)) unsupported.push(item.type);
        continue;
      }
      const file = item.getAsFile();
      if (file) files.push(file);
    }
  }
  if (files.length === 0 && unsupported.length === 0 && clipboard.files) {
    for (let i = 0; i < clipboard.files.length; i++) {
      const f = clipboard.files[i];
      if (isSupportedImageType(f.type)) files.push(f as File);
    }
  }
  return { files, unsupported };
}

/** File の中身を data URL の前後を除いた base64 文字列にする。 */
export function fileToBase64(file: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onerror = () => reject(new Error('画像を読み込めませんでした'));
    reader.onload = () => {
      const text = typeof reader.result === 'string' ? reader.result : '';
      const comma = text.indexOf(',');
      if (comma < 0) {
        reject(new Error('画像を読み込めませんでした'));
        return;
      }
      resolve(text.slice(comma + 1));
    };
    reader.readAsDataURL(file);
  });
}
