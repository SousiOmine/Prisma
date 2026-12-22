import type { UpdateStatus } from '../../bindings/github.com/SousiOmine/Prisma/models';

export type UpdateInfo = Pick<UpdateStatus, 'version' | 'error'>;

export function updatePercent(progress: number | null | undefined): number {
  return Math.max(0, Math.min(100, Math.round(progress ?? 0)));
}

export function isUpdateWorking(state: string): boolean {
  return (
    state === 'checking' ||
    state === 'available' ||
    state === 'downloading' ||
    state === 'verifying' ||
    state === 'installing'
  );
}

export function isUpdateDownloading(state: string): boolean {
  return state === 'available' || state === 'downloading';
}

export function updateWaitingLabel(state: string, percent: number, fallback = ''): string {
  switch (state) {
    case 'checking':
      return '確認中…';
    case 'available':
    case 'downloading':
      return `ダウンロード中 ${percent}%`;
    case 'verifying':
      return '検証中…';
    case 'installing':
      return '適用中…';
    default:
      return fallback;
  }
}

// アップデートダイアログの状態要約。
export function updateSummary(state: string, info: UpdateInfo = {}): string {
  switch (state) {
    case 'checking':
      return '最新のバージョンを確認しています…';
    case 'available':
      return `バージョン ${info.version} があります。ダウンロードを開始しています。`;
    case 'downloading':
      return `バージョン ${info.version} をダウンロードしています。`;
    case 'verifying':
      return 'ダウンロードした更新を検証しています…';
    case 'installing':
      return '更新を適用しています…';
    case 'ready':
      return `バージョン ${info.version} の準備ができました。再起動すると更新が反映されます。`;
    case 'up-to-date':
      return 'お使いの Prisma は最新です。';
    case 'error':
      return info.error || '更新を準備できませんでした。';
    default:
      return '更新を確認できます。';
  }
}

// 設定画面「この端末」に出す状態メッセージ。
export function updateStatusMessage(state: string, info: UpdateInfo = {}): string {
  switch (state) {
    case 'checking':
      return '最新のバージョンを確認しています…';
    case 'up-to-date':
      return '最新です。';
    case 'available':
    case 'downloading':
      return info.version
        ? `バージョン ${info.version} をダウンロードしています。`
        : '更新をダウンロードしています。';
    case 'verifying':
      return 'ダウンロードした更新を検証しています…';
    case 'installing':
      return '更新を適用しています…';
    case 'ready':
      return info.version
        ? `バージョン ${info.version} の準備ができました。再起動すると更新が反映されます。`
        : '更新の準備ができました。再起動すると更新が反映されます。';
    case 'error':
      return info.error || '更新を確認できませんでした。';
    default:
      return '';
  }
}
