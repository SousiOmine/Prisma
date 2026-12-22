import { describe, expect, test } from 'bun:test';
import { imageWidthFromAttr, resizeImageSize } from '../src/lib/imageResize';

const start = { width: 400, height: 200 };

describe('resizeImageSize', () => {
  test('右辺をドラッグすると幅が増え、高さは比を保って増える', () => {
    expect(resizeImageSize('right', start, 100, 0)).toEqual({ width: 500, height: 250 });
    expect(resizeImageSize('right', start, -100, 0)).toEqual({ width: 300, height: 150 });
  });

  test('左辺は逆向きの移動で広がる', () => {
    expect(resizeImageSize('left', start, -100, 0)).toEqual({ width: 500, height: 250 });
    expect(resizeImageSize('left', start, 100, 0)).toEqual({ width: 300, height: 150 });
  });

  test('上下の辺は縦の移動量で幅を決める', () => {
    expect(resizeImageSize('bottom', start, 0, 50)).toEqual({ width: 500, height: 250 });
    expect(resizeImageSize('top', start, 0, -50)).toEqual({ width: 500, height: 250 });
    expect(resizeImageSize('top', start, 0, 50)).toEqual({ width: 300, height: 150 });
  });

  test('角は横と縦の移動のうち大きく動いた方に合わせる', () => {
    expect(resizeImageSize('bottom-right', start, 100, 0)).toEqual({ width: 500, height: 250 });
    expect(resizeImageSize('bottom-right', start, 0, 50)).toEqual({ width: 500, height: 250 });
    expect(resizeImageSize('bottom-right', start, 10, 100)).toEqual({ width: 600, height: 300 });
    expect(resizeImageSize('top-left', start, -100, 0)).toEqual({ width: 500, height: 250 });
    expect(resizeImageSize('top-left', start, 0, -50)).toEqual({ width: 500, height: 250 });
  });

  test('最小幅を下回らない', () => {
    expect(resizeImageSize('right', start, -1000, 0)).toEqual({ width: 48, height: 24 });
  });

  test('最大幅を超えない', () => {
    expect(resizeImageSize('right', start, 1000, 0, 48, 600)).toEqual({ width: 600, height: 300 });
  });

  test('最大幅が最小幅より小さくても最小幅を優先する', () => {
    expect(resizeImageSize('right', start, 0, 0, 48, 20)).toEqual({ width: 48, height: 24 });
  });

  test('縦長の画像でも比を保つ', () => {
    expect(resizeImageSize('right', { width: 200, height: 800 }, 100, 0)).toEqual({
      width: 300,
      height: 1200,
    });
  });

  test('大きさが 0 のときは 0 を返す', () => {
    expect(resizeImageSize('right', { width: 0, height: 0 }, 10, 10)).toEqual({ width: 0, height: 0 });
  });
});

describe('imageWidthFromAttr', () => {
  test('数値と px 付きの文字列から幅を取り出す', () => {
    expect(imageWidthFromAttr(640)).toBe(640);
    expect(imageWidthFromAttr('640')).toBe(640);
    expect(imageWidthFromAttr(' 320.5 ')).toBe(320.5);
  });

  test('数値でない値は null', () => {
    expect(imageWidthFromAttr(null)).toBe(null);
    expect(imageWidthFromAttr(undefined)).toBe(null);
    expect(imageWidthFromAttr(0)).toBe(null);
    expect(imageWidthFromAttr(-10)).toBe(null);
    expect(imageWidthFromAttr('640px')).toBe(null);
    expect(imageWidthFromAttr('100%')).toBe(null);
    expect(imageWidthFromAttr('auto')).toBe(null);
    expect(imageWidthFromAttr('')).toBe(null);
    expect(imageWidthFromAttr(Number.NaN)).toBe(null);
  });
});
