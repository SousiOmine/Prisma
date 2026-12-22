import { describe, expect, test } from 'bun:test';
import { fitImageSize, sniffImageType } from '../src/lib/imageCompress';

describe('fitImageSize', () => {
  test('長辺が上限以下ならそのまま', () => {
    expect(fitImageSize(800, 600)).toEqual({ width: 800, height: 600, scaled: false });
    expect(fitImageSize(1920, 1080)).toEqual({ width: 1920, height: 1080, scaled: false });
  });

  test('横長は幅を上限に合わせて高さを比例縮小する', () => {
    expect(fitImageSize(4000, 3000)).toEqual({ width: 1920, height: 1440, scaled: true });
  });

  test('縦長は高さを上限に合わせる', () => {
    expect(fitImageSize(1000, 4000)).toEqual({ width: 480, height: 1920, scaled: true });
  });

  test('縮小後も 1 ピクセルを下回らない', () => {
    expect(fitImageSize(10000, 1)).toEqual({ width: 1920, height: 1, scaled: true });
  });

  test('サイズが 0 のときはそのまま', () => {
    expect(fitImageSize(0, 0)).toEqual({ width: 0, height: 0, scaled: false });
  });
});

describe('sniffImageType', () => {
  test('先頭バイトから種類を判定する', async () => {
    expect(await sniffImageType(new Blob([new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a])]))).toBe('png');
    expect(await sniffImageType(new Blob([new Uint8Array([0xff, 0xd8, 0xff, 0xe0])]))).toBe('jpeg');
    expect(await sniffImageType(new Blob(['GIF89a\x01\x00']))).toBe('gif');
    expect(await sniffImageType(new Blob(['RIFF\x00\x00\x00\x00WEBPVP8 ']))).toBe('webp');
    expect(await sniffImageType(new Blob(['BM\x00\x00']))).toBe('bmp');
  });

  test('画像でないデータは空を返す', async () => {
    expect(await sniffImageType(new Blob(['<!doctype html><html>']))).toBe('');
  });
});
