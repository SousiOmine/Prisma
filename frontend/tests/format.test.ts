import { describe, expect, test } from 'bun:test';
import { errorMessage, formatOrigin } from '../src/lib/format';

describe('errorMessage', () => {
  test('内部エラーに付く前置きを取り除く', () => {
    expect(errorMessage(new Error('vault: メモ以外のファイルが含まれています: Rubbish/tmp/lock'))).toBe(
      'メモ以外のファイルが含まれています: Rubbish/tmp/lock',
    );
    expect(errorMessage('Binding call failed: vault: ノートブックが見つかりません')).toBe(
      'ノートブックが見つかりません',
    );
  });

  test('前置きのないメッセージはそのまま返す', () => {
    expect(errorMessage('保存できません')).toBe('保存できません');
  });
});

describe('formatOrigin', () => {
  test('ノートブックの階層を読みやすく区切る', () => {
    expect(formatOrigin('仕事/企画')).toBe('仕事 / 企画');
  });

  test('元の場所が無ければ未分類', () => {
    expect(formatOrigin('')).toBe('未分類');
  });
});
