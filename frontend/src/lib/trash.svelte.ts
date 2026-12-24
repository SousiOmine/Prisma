// ごみ箱の一覧・詳細の読み込みと、元に戻す・完全に削除する操作。

import { AppService } from '../../bindings/github.com/SousiOmine/Prisma';
import type { TrashEntry } from '../../bindings/github.com/SousiOmine/Prisma/internal/core/models';
import { errorMessage } from './format';
import type { createToast } from './toast.svelte';
import type { WorkspaceState } from './workspaceState.svelte';

export interface TrashDeps {
  toast: ReturnType<typeof createToast>;
  loadNotebooks: () => Promise<boolean> | void;
  loadTags: () => Promise<void> | void;
}

export function createTrash(s: WorkspaceState, deps: TrashDeps) {
  async function loadTrash() {
    const lib = s.activeLibraryId;
    if (!lib) {
      s.trashEntries = [];
      return;
    }
    const seq = s.trashListSeq.begin();
    s.trashLoading = true;
    try {
      const res = (await AppService.ListTrash(lib)) ?? [];
      if (!s.trashListSeq.isCurrent(seq)) return;
      s.trashEntries = res;
      if (s.selectedTrashName && !res.some((e) => e.name === s.selectedTrashName)) {
        closeMobileTrash();
      }
    } catch (err) {
      if (s.trashListSeq.isCurrent(seq)) deps.toast.show(errorMessage(err));
    } finally {
      if (s.trashListSeq.isCurrent(seq)) s.trashLoading = false;
    }
  }

  async function selectTrash(name: string) {
    if (name === s.selectedTrashName) return;
    const lib = s.activeLibraryId;
    if (!lib) return;
    const seq = s.trashOpenSeq.begin();
    s.selectedTrashName = name;
    try {
      const d = await AppService.GetTrash(lib, name);
      if (!s.trashOpenSeq.isCurrent(seq) || s.selectedTrashName !== name) return;
      s.currentTrash = d;
    } catch (err) {
      if (!s.trashOpenSeq.isCurrent(seq) || s.selectedTrashName !== name) return;
      s.selectedTrashName = '';
      s.currentTrash = null;
      deps.toast.show(errorMessage(err));
    }
  }

  function closeMobileTrash() {
    s.trashOpenSeq.invalidate();
    s.selectedTrashName = '';
    s.currentTrash = null;
  }

  function restoreCurrentTrash() {
    if (s.currentTrash) void restoreTrash(s.currentTrash.name);
  }

  function deleteCurrentTrash() {
    if (s.currentTrash) askDeleteTrashEntry(s.currentTrash);
  }

  async function restoreTrash(name: string) {
    const lib = s.activeLibraryId;
    if (!lib || s.trashBusy) return;
    s.trashBusy = true;
    try {
      const d = await AppService.RestoreTrash(lib, name);
      if (lib !== s.activeLibraryId) return;
      s.trashEntries = s.trashEntries.filter((e) => e.name !== name);
      if (s.selectedTrashName === name) closeMobileTrash();
      deps.toast.show(d?.title ? `「${d.title}」を元に戻しました` : 'メモを元に戻しました');
    } catch (err) {
      if (lib === s.activeLibraryId) deps.toast.show(errorMessage(err));
    } finally {
      if (lib === s.activeLibraryId) {
        void deps.loadNotebooks();
        void deps.loadTags();
        await loadTrash();
      }
      s.trashBusy = false;
    }
  }

  function askDeleteTrashEntry(entry: TrashEntry) {
    const lib = s.activeLibraryId;
    if (!lib) return;
    s.confirm = {
      title: 'メモを完全に削除',
      message: `「${entry.title || '無題'}」を完全に削除します。元に戻せません。`,
      confirmLabel: '完全に削除',
      action: async () => {
        await AppService.DeleteTrashEntry(lib, entry.name);
        s.trashEntries = s.trashEntries.filter((e) => e.name !== entry.name);
        if (s.selectedTrashName === entry.name) closeMobileTrash();
        deps.toast.show('メモを完全に削除しました');
        await loadTrash();
      },
    };
  }

  function askEmptyTrash() {
    const lib = s.activeLibraryId;
    if (!lib || s.trashEntries.length === 0) return;
    const count = s.trashEntries.length;
    s.confirm = {
      title: 'ごみ箱を空にする',
      message: `ごみ箱にある${count}件のメモを完全に削除します。元に戻せません。`,
      confirmLabel: '空にする',
      action: async () => {
        await AppService.EmptyTrash(lib);
        s.trashOpenSeq.invalidate();
        s.selectedTrashName = '';
        s.currentTrash = null;
        s.trashEntries = [];
        deps.toast.show('ごみ箱を空にしました');
        await loadTrash();
      },
    };
  }

  return {
    loadTrash,
    selectTrash,
    closeMobileTrash,
    restoreCurrentTrash,
    deleteCurrentTrash,
    restoreTrash,
    askDeleteTrashEntry,
    askEmptyTrash,
  };
}
