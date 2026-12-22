// エディタへ添付する画像の自動圧縮。長辺を IMAGE_MAX_EDGE に収まるよう
// 縮小して WebP に変換する。設定が「元の画質のまま」なら呼ばない。

/** 圧縮後に画像の長辺が収まる最大ピクセル数。 */
export const IMAGE_MAX_EDGE = 1920;

/** WebP に変換するときの品質。 */
export const IMAGE_WEBP_QUALITY = 0.85;

/** 圧縮前のファイルとして受け付ける上限バイト数。 */
export const MAX_SOURCE_IMAGE_BYTES = 100 * 1024 * 1024;

/** デコードして圧縮にかける画像の最大画素数。これを超える画像はそのまま返す。 */
export const MAX_COMPRESS_PIXELS = 80_000_000;

export type ImageKind = 'png' | 'jpeg' | 'gif' | 'webp' | 'bmp' | '';

/** ファイル先頭のバイト列から画像の種類を判定する。MIME タイプが空でも見分ける。 */
export async function sniffImageType(blob: Blob): Promise<ImageKind> {
  try {
    const b = new Uint8Array(await blob.slice(0, 12).arrayBuffer());
    if (b.length >= 8 && b[0] === 0x89 && b[1] === 0x50 && b[2] === 0x4e && b[3] === 0x47) return 'png';
    if (b.length >= 3 && b[0] === 0xff && b[1] === 0xd8 && b[2] === 0xff) return 'jpeg';
    if (b.length >= 6 && b[0] === 0x47 && b[1] === 0x49 && b[2] === 0x46 && b[3] === 0x38) return 'gif';
    if (
      b.length >= 12 &&
      b[0] === 0x52 && b[1] === 0x49 && b[2] === 0x46 && b[3] === 0x46 &&
      b[8] === 0x57 && b[9] === 0x45 && b[10] === 0x42 && b[11] === 0x50
    ) {
      return 'webp';
    }
    if (b.length >= 2 && b[0] === 0x42 && b[1] === 0x4d) return 'bmp';
  } catch {
    // 読めないファイルは不明として返す。
  }
  return '';
}

export interface FittedImageSize {
  width: number;
  height: number;
  /** 長辺が maxEdge を超えていたので縮小したか。 */
  scaled: boolean;
}

/** 縦横比を保ったまま長辺が maxEdge 以下になるサイズを返す。 */
export function fitImageSize(width: number, height: number, maxEdge = IMAGE_MAX_EDGE): FittedImageSize {
  const long = Math.max(width, height);
  if (long <= 0) return { width, height, scaled: false };
  if (long <= maxEdge) return { width, height, scaled: false };
  const ratio = maxEdge / long;
  return {
    width: Math.max(1, Math.round(width * ratio)),
    height: Math.max(1, Math.round(height * ratio)),
    scaled: true,
  };
}

function canvasToBlob(canvas: HTMLCanvasElement, type: string, quality?: number): Promise<Blob | null> {
  return new Promise((resolve) => canvas.toBlob((b) => resolve(b), type, quality));
}

async function hasApngChunk(blob: Blob): Promise<boolean> {
  try {
    const b = new Uint8Array(await blob.slice(0, 4096).arrayBuffer());
    for (let i = 0; i + 4 <= b.length; i++) {
      if (b[i] === 0x61 && b[i + 1] === 0x63 && b[i + 2] === 0x54 && b[i + 3] === 0x4c) return true;
    }
  } catch {
    // 読めないときはアニメーションでないものとして扱う。
  }
  return false;
}

/**
 * 画像を縮小して WebP に変換する。変換できない形式のときや、縮小せず
 * 変換後も元より小さくならないときは元の Blob を返す。
 * アニメーション GIF は動きを保つため変換しない。
 */
export async function compressImage(blob: Blob): Promise<Blob> {
  if (blob.size === 0 || blob.type === 'image/gif' || blob.type === 'image/webp') return blob;
  const kind = await sniffImageType(blob);
  // アニメーション GIF は動きを保つため変換しない（MIME タイプが空でも見分ける）。
  if (kind === 'gif') return blob;
  // アニメーション PNG（APNG）も動きを保つため変換しない。
  if (kind === 'png' && (await hasApngChunk(blob))) return blob;
  // WebP は既に圧縮済みで、アニメーションのものもあるのでそのまま扱う。
  if (kind === 'webp') return blob;
  let bitmap: ImageBitmap;
  try {
    // EXIF の向きを反映してデコードする（対応していない実装では引数なしに戻す）。
    bitmap = await createImageBitmap(blob, { imageOrientation: 'from-image' });
  } catch {
    try {
      bitmap = await createImageBitmap(blob);
    } catch {
      return blob;
    }
  }
  try {
    if (bitmap.width * bitmap.height > MAX_COMPRESS_PIXELS) return blob;
    const { width, height } = fitImageSize(bitmap.width, bitmap.height);
    const canvas = document.createElement('canvas');
    canvas.width = width;
    canvas.height = height;
    const ctx = canvas.getContext('2d');
    if (!ctx) return blob;
    ctx.imageSmoothingEnabled = true;
    ctx.imageSmoothingQuality = 'high';
    ctx.drawImage(bitmap, 0, 0, width, height);
    let out = await canvasToBlob(canvas, 'image/webp', IMAGE_WEBP_QUALITY);
    if (out && out.type !== 'image/webp') out = null; // WebP を作れない環境
    if (!out) {
      const keepAlpha = kind === 'png' || blob.type === 'image/png';
      out = await canvasToBlob(canvas, keepAlpha ? 'image/png' : 'image/jpeg', 0.85);
    }
    if (!out || out.size === 0) return blob;
    // 変換した結果が元より小さくならなければ元の画像を使う。
    if (out.size >= blob.size) return blob;
    return out;
  } finally {
    bitmap.close?.();
  }
}
