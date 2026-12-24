// 画面のライフサイクル。イベント購読、キーボード操作、Android の戻る操作、
// フォーカス復帰時の再読み込み、終了要求への応答をまとめる。

import { Events } from '@wailsio/runtime';
import { AppService } from '../../bindings/github.com/SousiOmine/Prisma';
import { applyKeyboardInset, watchSystemTheme } from './appearance';
import { errorMessage } from './format';
import { keyboardHeightFromEvent } from './safeArea';
import type { createToast } from './toast.svelte';
import type { createUpdates } from './update.svelte';
import type { createLibraryActions } from './libraryActions.svelte';
import type { createMemoActions } from './memoActions.svelte';
import type { createPairing } from './pairing.svelte';
import type { createPreferences } from './preferences.svelte';
import type { createShare } from './share.svelte';
import type { createTrash } from './trash.svelte';
import type { createViewLoader } from './viewLoader.svelte';
import type { WorkspaceState } from './workspaceState.svelte';

export interface ShellDeps {
  toast: ReturnType<typeof createToast>;
  updates: ReturnType<typeof createUpdates>;
  /** 終了前に編集中の内容を保存する。 */
  flush: () => Promise<void> | undefined;
  /** 設定画面に開いているサブ画面を閉じてもらう。 */
  settingsBack: () => boolean;
  view: ReturnType<typeof createViewLoader>;
  trash: ReturnType<typeof createTrash>;
  memo: ReturnType<typeof createMemoActions>;
  share: ReturnType<typeof createShare>;
  pairing: ReturnType<typeof createPairing>;
  library: ReturnType<typeof createLibraryActions>;
  preferences: ReturnType<typeof createPreferences>;
}

export function createShell(s: WorkspaceState, deps: ShellDeps) {
  let shareUnsubscribe: (() => void) | undefined;
  let pairUnsubscribe: (() => void) | undefined;
  let quitUnsubscribe: (() => void) | undefined;
  let libraryChangeUnsubscribe: (() => void) | undefined;
  let keyboardUnsubscribe: (() => void) | undefined;
  let lastFocusRefresh = 0;
  let focusTimer: ReturnType<typeof setTimeout> | undefined;

  // 画面にモーダルが開いているか。戻る操作とキー操作で同じ判定を使う。
  function hasOpenDialog(): boolean {
    return (
      s.settingsOpen ||
      s.showLibraryDialog ||
      !!s.renameTarget ||
      !!s.confirm ||
      deps.updates.dialogOpen ||
      s.pairRequests.length > 0 ||
      !!s.moveTargetId
    );
  }

  function onGlobalKey(e: KeyboardEvent) {
    const mod = e.metaKey || e.ctrlKey;
    if (mod && !e.shiftKey && !e.altKey && e.key.toLowerCase() === 'n') {
      e.preventDefault();
      if (s.appState && !hasOpenDialog()) void deps.memo.newMemo();
    }
  }

  // Android の戻る操作。開いているダイアログやメニューを閉じ、サイドバー →
  // エディタ → 一覧の順に戻る。どれも当てはまらないときは 'unhandled' を返し、
  // ネイティブ側の既定動作（アプリを閉じる）に任せる。
  function androidBack(): 'handled' | 'unhandled' {
    if (s.settingsOpen) {
      if (deps.settingsBack()) return 'handled';
      s.settingsOpen = false;
      return 'handled';
    }
    if (s.showLibraryDialog) {
      s.showLibraryDialog = false;
      return 'handled';
    }
    if (s.renameTarget) {
      if (!s.renameBusy) s.renameTarget = null;
      return 'handled';
    }
    if (s.confirm) {
      if (!s.confirmBusy) s.confirm = null;
      return 'handled';
    }
    if (deps.updates.dialogOpen) {
      deps.updates.closeDialog();
      return 'handled';
    }
    if (s.pairRequests.length) {
      if (!s.pairBusy) void deps.pairing.answerPair(false);
      return 'handled';
    }
    if (s.moveTargetId) {
      if (!s.moveBusy) s.moveTargetId = '';
      return 'handled';
    }

    // 子コンポーネントのメニューやダイアログは Escape で閉じる。
    const esc = new KeyboardEvent('keydown', { key: 'Escape', code: 'Escape', bubbles: true, cancelable: true });
    document.dispatchEvent(esc);
    if (esc.defaultPrevented) return 'handled';

    if (s.narrow && s.mobileNavOpen) {
      s.mobileNavOpen = false;
      return 'handled';
    }
    if (s.currentTrash) {
      deps.trash.closeMobileTrash();
      return 'handled';
    }
    if (s.currentMemo) {
      void deps.memo.closeMobileEditor();
      return 'handled';
    }
    if (s.searchQuery.trim()) {
      deps.view.handleQuery('');
      return 'handled';
    }
    if (s.viewKind !== 'all') {
      void deps.view.handleSelectView(s.activeLibraryId, 'all');
      return 'handled';
    }
    return 'unhandled';
  }

  function onWindowFocus() {
    if (s.booting || !s.activeLibraryId) return;
    const now = Date.now();
    if (now - lastFocusRefresh < 1200) return;
    lastFocusRefresh = now;
    focusTimer = setTimeout(() => {
      focusTimer = undefined;
      void (async () => {
        // 先に保存すると外部の変更を上書きするので、読み直してから判断する。
        if (s.activeLibraryId) await deps.view.refreshLibrary();
      })();
    }, 150);
  }

  // 終了要求を受けたら、このウィンドウの未保存内容を保存してから応答する。
  // すべてのウィンドウが応答するとバックエンドが終了する。
  async function finishQuit(token: string) {
    try {
      await deps.flush();
    } catch {
      // 保存できなくても終了は続ける。
    }
    try {
      await AppService.QuitReady(token);
    } catch {
      // 失敗してもバックエンドのタイムアウトで終了する。
    }
  }

  async function requestQuit() {
    try {
      await AppService.RequestQuit();
    } catch (err) {
      deps.toast.show(errorMessage(err));
    }
  }

  // 画面が載ったときにイベント購読と初期読み込みを始め、外れるときに片付ける。
  function mount(): () => void {
    void deps.library.boot();
    void deps.updates.init();
    void deps.preferences.fetchVersion();
    void deps.preferences.refreshSafeArea();
    const mq = window.matchMedia('(max-width: 840px)');
    const syncNarrow = () => {
      s.narrow = mq.matches;
      if (!s.narrow) s.mobileNavOpen = false;
    };
    syncNarrow();
    mq.addEventListener('change', syncNarrow);
    const unwatchTheme = watchSystemTheme(() => deps.preferences.syncTheme());
    shareUnsubscribe = Events.On('prisma:share', (event) => {
      const data = event.data as { text?: string; subject?: string } | null;
      if (data && typeof data.text === 'string' && data.text.trim()) {
        void deps.share.applyShare({ text: data.text, subject: typeof data.subject === 'string' ? data.subject : undefined });
      }
    });
    void deps.preferences.loadPlatform();
    void deps.pairing.loadPendingPairs();
    pairUnsubscribe = Events.On('prisma:pair-request', (event) => deps.pairing.addPairRequest(event.data));
    quitUnsubscribe = Events.On('prisma:quit-request', (event) => {
      const data = event.data as { token?: unknown } | null;
      const token = data && typeof data.token === 'string' ? data.token : '';
      void finishQuit(token);
    });
    libraryChangeUnsubscribe = Events.On('prisma:library-changed', (event) => {
      const data = event.data as { libraryId?: unknown } | null;
      if (data && typeof data.libraryId === 'string' && data.libraryId === s.activeLibraryId) {
        void deps.view.reloadFromExternalChange();
      }
    });
    // Android ではソフトウェアキーボードが開いても画面が縮まないため、
    // キーボードの高さを画面下の余白に入れ、下部のUIをキーボードの上に保つ。
    keyboardUnsubscribe = Events.On('common:keyboard', (event) => {
      applyKeyboardInset(keyboardHeightFromEvent(event.data));
    });
    const onResize = () => {
      void deps.preferences.refreshSafeArea();
    };
    window.addEventListener('keydown', onGlobalKey);
    window.addEventListener('focus', onWindowFocus);
    window.addEventListener('resize', onResize);
    window.__prismaAndroidBack = androidBack;
    return () => {
      delete window.__prismaAndroidBack;
      deps.toast.dispose();
      deps.updates.dispose();
      shareUnsubscribe?.();
      pairUnsubscribe?.();
      quitUnsubscribe?.();
      libraryChangeUnsubscribe?.();
      keyboardUnsubscribe?.();
      mq.removeEventListener('change', syncNarrow);
      unwatchTheme();
      window.removeEventListener('keydown', onGlobalKey);
      window.removeEventListener('focus', onWindowFocus);
      window.removeEventListener('resize', onResize);
      deps.view.dispose();
      clearTimeout(focusTimer);
    };
  }

  return {
    mount,
    requestQuit,
  };
}
