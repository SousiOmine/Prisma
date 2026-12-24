// 確認ダイアログの実行と取り消し。

import { errorMessage } from './format';
import type { createToast } from './toast.svelte';
import type { WorkspaceState } from './workspaceState.svelte';

export interface DialogDeps {
  toast: ReturnType<typeof createToast>;
}

export function createDialogs(s: WorkspaceState, deps: DialogDeps) {
  async function runConfirm() {
    const c = s.confirm;
    if (!c || s.confirmBusy) return;
    s.confirmBusy = true;
    try {
      await c.action();
    } catch (err) {
      deps.toast.show(errorMessage(err));
    } finally {
      s.confirmBusy = false;
      s.confirm = null;
    }
  }

  function cancelConfirm() {
    if (!s.confirmBusy) s.confirm = null;
  }

  return {
    runConfirm,
    cancelConfirm,
  };
}
