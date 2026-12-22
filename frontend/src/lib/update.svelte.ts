import { Events } from '@wailsio/runtime';
import { AppService } from '../../bindings/github.com/SousiOmine/Prisma';
import type { UpdateStatus } from '../../bindings/github.com/SousiOmine/Prisma/models';
import { errorMessage } from './format';

const UPDATE_EVENT = 'prisma:update';
const visibleStates = new Set(['available', 'downloading', 'verifying', 'installing', 'ready', 'error']);
const workingStates = new Set(['checking', 'available', 'downloading', 'verifying', 'installing']);

function hasUpdate(s: UpdateStatus | null): boolean {
  return !!s && !!s.version && visibleStates.has(s.state);
}

export interface UpdateDeps {
  /** 再起動の前に、編集中のメモを保存する。 */
  flush: () => Promise<void> | undefined;
  /** 再起動に失敗したことを知らせる。 */
  notify: (msg: string) => void;
  /** 手動確認の結果を作るときの現在のバージョン。 */
  currentVersion: () => string;
}

// アプリ内更新の状態と `prisma:update` イベントの購読をまとめる。
export function createUpdates(deps: UpdateDeps) {
  let status = $state<UpdateStatus | null>(null);
  let dialogOpen = $state(false);
  let restarting = $state(false);
  let unsubscribe: (() => void) | undefined;
  let checkTimer: ReturnType<typeof setTimeout> | undefined;
  let disposed = false;

  async function init() {
    disposed = false;
    unsubscribe = Events.On(UPDATE_EVENT, (event) => {
      const next = event.data as UpdateStatus | null;
      if (next && typeof next === 'object') status = next;
    });
    try {
      status = await AppService.GetUpdateStatus();
    } catch {
      return;
    }
    if (disposed) return;
    // 起動直後は書き始めを妨げないよう、少し待ってから確認する。
    checkTimer = setTimeout(() => {
      checkTimer = undefined;
      void AppService.CheckForUpdates().catch(() => {});
    }, 2500);
  }

  function dispose() {
    disposed = true;
    unsubscribe?.();
    unsubscribe = undefined;
    clearTimeout(checkTimer);
    checkTimer = undefined;
  }

  async function restart() {
    if (!status || status.state !== 'ready' || restarting) return;
    restarting = true;
    try {
      await deps.flush();
      await AppService.RestartToUpdate();
    } catch (err) {
      restarting = false;
      deps.notify(errorMessage(err));
    }
  }

  // 設定画面や「再試行」から呼ぶ、利用者が頼んだ更新確認。結果は status に
  // 反映され、確認そのものに失敗したときは error として画面に出る。
  async function checkManually() {
    if (status && (workingStates.has(status.state) || status.state === 'ready')) return;
    const base: UpdateStatus = status ?? {
      currentVersion: deps.currentVersion(),
      state: 'idle',
      progress: 0,
    };
    status = {
      ...base,
      state: 'checking',
      version: '',
      notes: '',
      publishedAt: '',
      size: 0,
      progress: 0,
      error: '',
    };
    try {
      await AppService.CheckForUpdatesManually();
    } catch (err) {
      status = { ...(status ?? base), state: 'error', error: errorMessage(err) };
    }
  }

  function retry() {
    void checkManually();
  }

  function openDialog() {
    dialogOpen = true;
  }

  function closeDialog() {
    if (!restarting) dialogOpen = false;
  }

  return {
    get status() {
      return status;
    },
    /** サイドバーや通知に出す、利用者に見せるべき更新だけ。 */
    get notice() {
      return hasUpdate(status) ? status : null;
    },
    get dialogOpen() {
      return dialogOpen;
    },
    get restarting() {
      return restarting;
    },
    init,
    dispose,
    restart,
    checkManually,
    retry,
    openDialog,
    closeDialog,
  };
}
