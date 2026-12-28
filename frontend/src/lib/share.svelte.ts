// 共有メニューから渡されたテキストや URL をメモとして保存する。

import { AppService } from '../../bindings/github.com/SousiOmine/Prisma';
import { errorMessage } from './format';
import type { createToast } from './toast.svelte';
import type { WorkspaceState } from './workspaceState.svelte';

export interface ShareDeps {
  toast: ReturnType<typeof createToast>;
  loadMemos: () => Promise<void>;
  loadNotebooks: () => Promise<boolean>;
  closeMobileTrash: () => void;
  /** 保存先が別のライブラリなら、そのライブラリへ切り替える。 */
  activateLibrary: (id: string) => Promise<void>;
}

export function createShare(s: WorkspaceState, deps: ShareDeps) {
  let sharedBusy = $state(false);
  let pendingShare = $state<{ text: string; subject?: string } | null>(null);

  // 共有メニューから渡されたテキストや URL を 1 件のメモにする。URL なら
  // ページの本文と画像を Go 側で取得して保存する。
  async function applyShare(input: { text: string; subject?: string }) {
    if (sharedBusy) return;
    if (!s.appState || !s.activeLibraryId) {
      pendingShare = input;
      deps.toast.show('ライブラリを作ると共有された内容を保存します');
      return;
    }
    pendingShare = null;
    sharedBusy = true;
    deps.toast.show('共有された内容をメモにしています…');
    try {
      // 共有されたメモは、開いている画面のノートブックではなく設定画面の
      // 保存先へ入れる。
      const d = await AppService.ClipSharedToDestination(input.text, input.subject ?? '');
      if (!d) return;
      if (d.libraryId && d.libraryId !== s.activeLibraryId) {
        await deps.activateLibrary(d.libraryId);
      } else {
        if (s.viewKind === 'trash') {
          s.viewKind = 'all';
          s.viewNotebookId = '';
          s.viewTag = '';
          s.searchQuery = '';
          deps.closeMobileTrash();
        } else if (s.viewKind === 'tag') {
          s.viewKind = 'all';
          s.viewTag = '';
        }
        if (s.searchQuery.trim()) s.searchQuery = '';
        await deps.loadMemos();
      }
      s.selectedMemoId = d.id;
      s.currentMemo = d;
      s.memoSeq.invalidate();
      s.memoLoading = false;
      deps.toast.show('共有された内容をメモにしました');
      void deps.loadNotebooks();
    } catch (err) {
      deps.toast.show(errorMessage(err));
    } finally {
      sharedBusy = false;
    }
  }

  function flushPendingShare() {
    if (!pendingShare || !s.activeLibraryId) return;
    const p = pendingShare;
    pendingShare = null;
    void applyShare(p);
  }

  return {
    applyShare,
    flushPendingShare,
  };
}
