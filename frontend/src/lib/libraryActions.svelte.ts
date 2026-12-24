// 起動時の状態読み込み、ライブラリの追加・削除・切り替え。

import { AppService } from '../../bindings/github.com/SousiOmine/Prisma';
import type { LibraryInfo } from '../../bindings/github.com/SousiOmine/Prisma/internal/core/models';
import { pickAndroidFolder } from './androidFolder';
import { errorMessage } from './format';
import type { WorkspaceState } from './workspaceState.svelte';

export interface LibraryActionDeps {
  resetViewState: (opts?: { clearMemos?: boolean; clearTrash?: boolean }) => void;
  refreshLibrary: () => Promise<void>;
  flushPendingShare: () => void;
  loadPlatform: () => Promise<void>;
}

export function createLibraryActions(s: WorkspaceState, deps: LibraryActionDeps) {
  async function activateLibrary(id: string) {
    s.activeLibraryId = id;
    localStorage.setItem('prisma.lastLibrary', id);
    deps.resetViewState({ clearMemos: true, clearTrash: true });
    await deps.refreshLibrary();
    deps.flushPendingShare();
  }

  async function boot() {
    try {
      const st = await AppService.GetState();
      s.appState = st;
      if (st.appearance) s.appearance = st.appearance;
      if (st.editor?.imageQuality === 'original') s.imageQuality = 'original';
      else s.imageQuality = 'compress';
      const libs = st.libraries ?? [];
      if (libs.length) {
        const saved = localStorage.getItem('prisma.lastLibrary') ?? '';
        const pick =
          libs.find((l) => l.id === saved && !l.missing) ??
          libs.find((l) => !l.missing) ??
          libs[0];
        await activateLibrary(pick.id);
      }
    } catch (err) {
      s.bootError = errorMessage(err);
    } finally {
      s.booting = false;
    }
  }

  function askRemoveLibrary(lib: LibraryInfo) {
    s.confirm = {
      title: 'ライブラリを一覧から外す',
      message: `「${lib.name}」を Prisma の一覧から外します。フォルダとメモはそのまま残ります。`,
      confirmLabel: '外す',
      action: async () => {
        await AppService.RemoveLibrary(lib.id);
        s.appState = await AppService.GetState();
        if (s.activeLibraryId === lib.id) {
          const next = (s.appState.libraries ?? []).find((l) => !l.missing) ?? (s.appState.libraries ?? [])[0];
          if (next) {
            await activateLibrary(next.id);
          } else {
            s.activeLibraryId = '';
            deps.resetViewState({ clearMemos: true, clearTrash: true });
          }
        }
      },
    };
  }

  async function finishAddLibrary(lib: LibraryInfo) {
    s.appState = await AppService.GetState();
    s.showLibraryDialog = false;
    await activateLibrary(lib.id);
  }

  async function openExistingLibrary(): Promise<LibraryInfo | null> {
    if (!s.platform) await deps.loadPlatform();
    if (s.platform === 'android') {
      const folder = await pickAndroidFolder();
      if (!folder) return null;
      return await AppService.AddLibrary(folder);
    }
    return await AppService.AddLibraryFromDialog();
  }

  async function dialogOpenExisting() {
    const lib = await openExistingLibrary();
    if (!lib) return;
    await finishAddLibrary(lib);
  }

  async function dialogCreate(name: string) {
    const lib = await AppService.CreateLibrary(name);
    if (!lib) return;
    await finishAddLibrary(lib);
  }

  async function welcomeCreate(name: string) {
    const lib = await AppService.CreateLibrary(name);
    if (!lib) throw new Error('ライブラリを作成できませんでした');
    s.appState = await AppService.GetState();
    await activateLibrary(lib.id);
  }

  async function welcomeOpenExisting() {
    const lib = await openExistingLibrary();
    if (!lib) return;
    s.appState = await AppService.GetState();
    await activateLibrary(lib.id);
  }

  return {
    activateLibrary,
    boot,
    askRemoveLibrary,
    dialogOpenExisting,
    dialogCreate,
    welcomeCreate,
    welcomeOpenExisting,
  };
}
