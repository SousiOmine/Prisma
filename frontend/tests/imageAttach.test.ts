import { describe, expect, test } from 'bun:test';
import { clipboardImageFiles, isSupportedImageType, selectImageFiles } from '../src/lib/imageAttach';

function file(name: string, type: string): File {
  return new File(['x'], name, { type });
}

function clipboard(
  items: Array<{ kind: string; type: string; file?: File }>,
  text = '',
): {
  items: Array<{ kind: string; type: string; getAsFile(): File | null }>;
  getData(format: string): string;
} {
  return {
    items: items.map((it) => ({ kind: it.kind, type: it.type, getAsFile: () => it.file ?? null })),
    getData: (format) => (format === 'text/plain' ? text : ''),
  };
}

describe('clipboardImageFiles', () => {
  test('画像ファイルの項目だけを取り出す', () => {
    const png = file('shot.png', 'image/png');
    const jpg = file('photo.jpg', 'image/jpeg');
    const got = clipboardImageFiles(
      clipboard([
        { kind: 'string', type: 'text/plain' },
        { kind: 'file', type: 'image/png', file: png },
        { kind: 'file', type: 'image/jpeg', file: jpg },
      ]),
    );
    expect(got.files).toEqual([png, jpg]);
    expect(got.unsupported).toEqual([]);
  });

  test('文章が一緒に入っているときは画像として扱わない', () => {
    const got = clipboardImageFiles(
      clipboard([{ kind: 'file', type: 'image/png', file: file('a.png', 'image/png') }], 'ただの文章'),
    );
    expect(got.files).toEqual([]);
  });

  test('対応しない画像形式は unsupported に入れる', () => {
    const got = clipboardImageFiles(
      clipboard([{ kind: 'file', type: 'image/tiff', file: file('a.tiff', 'image/tiff') }]),
    );
    expect(got.files).toEqual([]);
    expect(got.unsupported).toEqual(['image/tiff']);
  });

  test('項目が無いときは files を見る', () => {
    const png = file('p.png', 'image/png');
    const got = clipboardImageFiles({ items: [], files: [png, file('a.txt', 'text/plain')] });
    expect(got.files).toEqual([png]);
  });

  test('クリップボードが無いときは空', () => {
    expect(clipboardImageFiles(null)).toEqual({ files: [], unsupported: [] });
  });
});

describe('selectImageFiles', () => {
  test('対応する画像と種類不明のファイルを残す', () => {
    const files = [file('a.png', 'image/png'), file('b.pdf', 'application/pdf'), file('c', '')];
    expect(selectImageFiles(files).map((f) => f.name)).toEqual(['a.png', 'c']);
  });

  test('MIME タイプの大文字小文字を区別しない', () => {
    expect(isSupportedImageType('IMAGE/PNG')).toBe(true);
    expect(isSupportedImageType('image/svg+xml')).toBe(false);
  });
});
