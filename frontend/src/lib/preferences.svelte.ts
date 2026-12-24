// 外観・画像の画質設定と、端末まわりの情報取得。

import { AppService } from '../../bindings/github.com/SousiOmine/Prisma';
import type { Appearance } from '../../bindings/github.com/SousiOmine/Prisma/internal/core/models';
import { applyAppearance, applySafeArea, resolvedDark } from './appearance';
import { errorMessage } from './format';
import { latest } from './seq';
import type { createToast } from './toast.svelte';
import type { WorkspaceState } from './workspaceState.svelte';

export interface PreferenceDeps {
  toast: ReturnType<typeof createToast>;
}

export function createPreferences(s: WorkspaceState, deps: PreferenceDeps) {
  let imageQualitySeq = 0;
  const appearanceSeq = latest();

  async function changeAppearance(next: Appearance) {
    const seq = appearanceSeq.begin();
    const prev = s.appearance;
    s.appearance = next;
    try {
      const saved = await AppService.SetAppearance(next.theme, next.accent);
      if (appearanceSeq.isCurrent(seq) && saved) s.appearance = saved;
    } catch (err) {
      if (appearanceSeq.isCurrent(seq)) s.appearance = prev;
      deps.toast.show(errorMessage(err));
    }
  }

  async function changeImageQuality(next: 'compress' | 'original') {
    const seq = ++imageQualitySeq;
    const prev = s.imageQuality;
    s.imageQuality = next;
    try {
      const saved = await AppService.SetImageQuality(next);
      if (seq === imageQualitySeq && saved) {
        s.imageQuality = saved.imageQuality === 'original' ? 'original' : 'compress';
      }
    } catch (err) {
      if (seq === imageQualitySeq) s.imageQuality = prev;
      deps.toast.show(errorMessage(err));
    }
  }

  function syncTheme() {
    applyAppearance(s.appearance);
    const dark = resolvedDark(s.appearance.theme);
    void AppService.SetSystemBars(dark).catch(() => {});
  }

  async function refreshSafeArea() {
    try {
      applySafeArea(await AppService.SafeArea());
    } catch {
      // システムバー余白が取れない環境では 0 のまま。
    }
  }

  async function fetchVersion() {
    try {
      s.version = await AppService.Version();
    } catch {
      // バージョンが取れなくても設定画面は開ける。
    }
  }

  async function loadPlatform() {
    try {
      s.platform = await AppService.Platform();
    } catch {
      // 取得できなくても画面は動かす。
    }
  }

  return {
    changeAppearance,
    changeImageQuality,
    syncTheme,
    refreshSafeArea,
    fetchVersion,
    loadPlatform,
  };
}
