import { Events } from '@wailsio/runtime';

// Android は Wails のフォルダ選択ダイアログを使えないため、端末のフォルダ選択
// 画面を開き、選ばれたフォルダのパスを "prisma:library-folder" イベントで受け取る。
export function pickAndroidFolder(): Promise<string | null> {
  return new Promise((resolve, reject) => {
    const wails = (window as unknown as { wails?: { pickLibraryFolder?: () => void } }).wails;
    if (!wails || typeof wails.pickLibraryFolder !== 'function') {
      reject(new Error('この端末ではフォルダを選べません'));
      return;
    }
    let done = false;
    let off: (() => void) | undefined;
    off = Events.On('prisma:library-folder', (event) => {
      if (done) return;
      done = true;
      off?.();
      const data = event.data as { path?: unknown; cancelled?: unknown; error?: unknown } | null;
      if (data && typeof data.path === 'string' && data.path) {
        resolve(data.path);
      } else if (data && data.cancelled) {
        resolve(null);
      } else {
        const message = data && typeof data.error === 'string' ? data.error : '';
        reject(new Error(message || 'フォルダを選べませんでした'));
      }
    });
    try {
      wails.pickLibraryFolder();
    } catch (err) {
      done = true;
      off?.();
      reject(err instanceof Error ? err : new Error(String(err)));
    }
  });
}
