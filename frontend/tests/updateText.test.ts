import { describe, expect, test } from 'bun:test';
import {
  isUpdateDownloading,
  isUpdateWorking,
  updatePercent,
  updateStatusMessage,
  updateSummary,
  updateWaitingLabel,
} from '../src/lib/updateText';

describe('updateText', () => {
  test('進捗を0から100に丸める', () => {
    expect(updatePercent(null)).toBe(0);
    expect(updatePercent(42.5)).toBe(43);
    expect(updatePercent(120)).toBe(100);
    expect(updatePercent(-5)).toBe(0);
  });

  test('作業中とダウンロード中の状態を判定する', () => {
    expect(isUpdateWorking('checking')).toBe(true);
    expect(isUpdateWorking('ready')).toBe(false);
    expect(isUpdateDownloading('available')).toBe(true);
    expect(isUpdateDownloading('downloading')).toBe(true);
    expect(isUpdateDownloading('installing')).toBe(false);
  });

  test('設定画面の状態別ラベル', () => {
    expect(updateWaitingLabel('checking', 0)).toBe('確認中…');
    expect(updateWaitingLabel('downloading', 55)).toBe('ダウンロード中 55%');
    expect(updateWaitingLabel('ready', 100, '')).toBe('');
    expect(updateSummary('available', { version: '1.2.3' })).toBe(
      'バージョン 1.2.3 があります。ダウンロードを開始しています。',
    );
    expect(updateSummary('error', { error: '失敗' })).toBe('失敗');
    expect(updateStatusMessage('up-to-date')).toBe('最新です。');
    expect(updateStatusMessage('ready', { version: '1.2.3' })).toContain('1.2.3');
    expect(updateStatusMessage('idle')).toBe('');
  });
});
