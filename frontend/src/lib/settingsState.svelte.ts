// 設定画面のデータ: ウェブクリップの保存先、ログイン時の自動起動、
// Android のアップデート確認。SettingsDialog から呼び出して使う。

import { AppService } from '../../bindings/github.com/SousiOmine/Prisma';
import type {
  WebClipSettings,
} from '../../bindings/github.com/SousiOmine/Prisma/internal/core/models';
import type { AutostartStatus } from '../../bindings/github.com/SousiOmine/Prisma/models';
import { errorMessage } from './format';

export type AndroidCheckState = 'idle' | 'checking' | 'up-to-date' | 'available' | 'error';

// ウェブクリップの保存先と、接続中のブラウザ。
function createWebClipState() {
  const st = $state({ webClip: null as WebClipSettings | null, error: '', saving: false, clearing: false });

  async function load() {
    try {
      st.webClip = await AppService.GetWebClipSettings();
    } catch (err) {
      st.error = errorMessage(err);
    }
  }

  async function changeDestination(raw: string) {
    if (!st.webClip || st.saving) return;
    const sep = raw.indexOf('\n');
    const libraryID = sep >= 0 ? raw.slice(0, sep) : '';
    const notebookID = sep >= 0 ? raw.slice(sep + 1) : '';
    st.saving = true;
    st.error = '';
    try {
      st.webClip = await AppService.SetWebClipDestination(libraryID, notebookID);
    } catch (err) {
      st.error = errorMessage(err);
      // 失敗したら選択欄を保存済みの値へ戻す。
      if (st.webClip) st.webClip = { ...st.webClip };
    } finally {
      st.saving = false;
    }
  }

  async function clearTokens() {
    if (!st.webClip || st.clearing) return;
    st.clearing = true;
    st.error = '';
    try {
      st.webClip = await AppService.ClearWebClipTokens();
    } catch (err) {
      st.error = errorMessage(err);
    } finally {
      st.clearing = false;
    }
  }

  return { state: st, load, changeDestination, clearTokens };
}

// ログイン時の自動起動の切り替え。
function createAutostartState() {
  let autostart = $state<AutostartStatus | null>(null);
  let autostartBusy = $state(false);
  let autostartError = $state('');

  async function load() {
    try {
      autostart = await AppService.GetAutostart();
    } catch (err) {
      autostartError = errorMessage(err);
    }
  }

  async function toggle() {
    if (!autostart || autostartBusy || !autostart.supported) return;
    autostartBusy = true;
    autostartError = '';
    try {
      autostart = await AppService.SetAutostart(!autostart.enabled);
    } catch (err) {
      autostartError = errorMessage(err);
    } finally {
      autostartBusy = false;
    }
  }

  return {
    get status() {
      return autostart;
    },
    get busy() {
      return autostartBusy;
    },
    get error() {
      return autostartError;
    },
    load,
    toggle,
  };
}

// Android 版のアップデート確認。
function createAndroidUpdateState() {
  let state = $state<AndroidCheckState>('idle');
  let version = $state('');
  let error = $state('');
  let opening = $state(false);

  async function check() {
    if (state === 'checking') return;
    state = 'checking';
    version = '';
    error = '';
    try {
      const res = await AppService.CheckAndroidUpdate();
      if (res?.available) {
        version = res.version ?? '';
        state = 'available';
      } else {
        state = 'up-to-date';
      }
    } catch (err) {
      error = errorMessage(err);
      state = 'error';
    }
  }

  async function openPage() {
    if (opening) return;
    opening = true;
    try {
      await AppService.OpenDownloadPage();
    } catch (err) {
      error = errorMessage(err);
      state = 'error';
    } finally {
      opening = false;
    }
  }

  return {
    get state() {
      return state;
    },
    get version() {
      return version;
    },
    get error() {
      return error;
    },
    get opening() {
      return opening;
    },
    check,
    openPage,
  };
}

export function createSettingsState() {
  const clip = createWebClipState();
  const autostart = createAutostartState();
  const android = createAndroidUpdateState();

  function load() {
    void clip.load();
    void autostart.load();
  }

  return { clip, autostart, android, load };
}

export type SettingsState = ReturnType<typeof createSettingsState>;
