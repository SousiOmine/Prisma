// 画面の状態モジュールと操作モジュールを組み立てて、相互の依存をつなぐ。

import type { MemoDetail } from '../../bindings/github.com/SousiOmine/Prisma/internal/core/models';
import { createDialogs } from './dialogs.svelte';
import { createLibraryActions } from './libraryActions.svelte';
import { createMemoActions } from './memoActions.svelte';
import { createMemoMove } from './memoMove.svelte';
import { createNotebookActions } from './notebookActions.svelte';
import { createPairing } from './pairing.svelte';
import { createPreferences } from './preferences.svelte';
import { createShare } from './share.svelte';
import { createShell } from './shell.svelte';
import { createTrash } from './trash.svelte';
import type { createToast } from './toast.svelte';
import type { createUpdates } from './update.svelte';
import { createViewLoader } from './viewLoader.svelte';
import type { WorkspaceState } from './workspaceState.svelte';

export interface WorkspaceDeps {
  toast: ReturnType<typeof createToast>;
  updates: ReturnType<typeof createUpdates>;
  flush: () => Promise<void> | undefined;
  isDirty: () => boolean;
  applyExternal: (m: MemoDetail) => boolean;
  settingsBack: () => boolean;
}

export function createWorkspace(s: WorkspaceState, deps: WorkspaceDeps) {
  const toast = deps.toast;

  const preferences = createPreferences(s, { toast });
  const pairing = createPairing(s, { toast });
  const dialogs = createDialogs(s, { toast });

  let view!: ReturnType<typeof createViewLoader>;
  const trash = createTrash(s, {
    toast,
    loadNotebooks: () => view.loadNotebooks(),
    loadTags: () => view.loadTags(),
  });
  view = createViewLoader(s, {
    toast,
    flush: deps.flush,
    isDirty: deps.isDirty,
    applyExternal: deps.applyExternal,
    loadTrash: () => trash.loadTrash(),
    closeMobileTrash: () => trash.closeMobileTrash(),
  });

  let share!: ReturnType<typeof createShare>;
  const library = createLibraryActions(s, {
    resetViewState: (opts) => view.resetViewState(opts),
    refreshLibrary: () => view.refreshLibrary(),
    flushPendingShare: () => share.flushPendingShare(),
    loadPlatform: () => preferences.loadPlatform(),
  });

  share = createShare(s, {
    toast,
    loadMemos: () => view.loadMemos(),
    loadNotebooks: () => view.loadNotebooks(),
    closeMobileTrash: () => trash.closeMobileTrash(),
    activateLibrary: (id) => library.activateLibrary(id),
  });

  const memo = createMemoActions(s, {
    toast,
    flush: deps.flush,
    loadMemos: () => view.loadMemos(),
    loadCurrentView: () => view.loadCurrentView(),
    loadNotebooks: () => view.loadNotebooks(),
    loadTags: () => view.loadTags(),
    closeMobileTrash: () => trash.closeMobileTrash(),
  });

  const memoMove = createMemoMove(s, {
    toast,
    flush: deps.flush,
    loadMemos: () => view.loadMemos(),
    loadNotebooks: () => view.loadNotebooks(),
    handleTrash: (id) => memo.handleTrash(id),
  });

  const notebooks = createNotebookActions(s, {
    toast,
    flush: deps.flush,
    loadNotebooks: () => view.loadNotebooks(),
    loadTags: () => view.loadTags(),
    loadMemos: () => view.loadMemos(),
    loadTrash: () => trash.loadTrash(),
  });

  const shell = createShell(s, {
    toast,
    updates: deps.updates,
    flush: deps.flush,
    settingsBack: deps.settingsBack,
    view,
    trash,
    memo,
    share,
    pairing,
    library,
    preferences,
  });

  return {
    view,
    trash,
    memo,
    memoMove,
    share,
    notebooks,
    library,
    preferences,
    pairing,
    dialogs,
    shell,
  };
}
