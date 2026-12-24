// メモ本文の自動保存。編集のたびに少し待って保存し、保存に失敗した内容は
// 間隔を伸ばしながら自動で再試行する。

import type { Editor } from '@tiptap/core';
import { AppService } from '../../bindings/github.com/SousiOmine/Prisma';
import type { MemoDetail } from '../../bindings/github.com/SousiOmine/Prisma/internal/core/models';
import { errorMessage } from './format';

export type SaveState = 'idle' | 'saving' | 'saved' | 'error';

type FailedSave = { id: string; title: string; html: string };

export interface MemoSaveDeps {
  getEditor: () => Editor | null;
  getCurrentId: () => string;
  getTitle: () => string;
  getLibraryId: () => string;
  /** IME の変換中か。変換中は保存を遅らせる。 */
  isComposing: () => boolean;
  /** 画像の添付や変換が終わるのを待つ必要があるか。 */
  hasPendingImages: () => boolean;
  waitForImages: () => Promise<void>;
  onError: (msg: string) => void;
  onSaved: (d: MemoDetail) => void;
  /** 保存でメモの更新日時が変わったとき。 */
  onUpdatedAt: (iso: string) => void;
}

export function createMemoSave(deps: MemoSaveDeps) {
  let saveState = $state<SaveState>('idle');
  let dirty = false;
  let saveTimer: ReturnType<typeof setTimeout> | undefined;
  let saving: Promise<void> | null = null;
  // 保存に失敗した内容を覚えておき、間隔を伸ばしながら自動で再試行する。
  const failedSaves = new Map<string, FailedSave>();
  let retryTimer: ReturnType<typeof setTimeout> | undefined;
  let retryRound = 0;
  let lastErrorToastAt = 0;
  let destroyed = false;

  function markDirty() {
    dirty = true;
    // 変換中は保存も画面状態の更新も遅らせ、確定後にまとめて行う。
    if (deps.isComposing()) return;
    saveState = 'saving';
    // 新しい編集内容をすぐ保存するので、前の失敗分の再試行は不要になる。
    forgetFailedSave(deps.getCurrentId());
    clearTimeout(saveTimer);
    saveTimer = setTimeout(() => {
      void flush();
    }, 700);
  }

  // 変換が始まったら、待っている自動保存を止める。確定後に markDirty で入れ直す。
  function pause() {
    clearTimeout(saveTimer);
    saveTimer = undefined;
  }

  async function flush(): Promise<void> {
    // 破棄やメモ切替のあとでも保存できるよう、編集器は呼び出した時点のものを覚えておく。
    const ed = deps.getEditor();
    clearTimeout(saveTimer);
    saveTimer = undefined;
    // 進行中の保存があれば終わるまで待つ。終了やノートブック削除の前に
    // 呼ばれたとき、保存が終わる前にファイルが動かないようにする。
    while (saving) {
      await saving;
    }
    // blob: / data: の画像や貼り付け中の画像があれば、終わるのを待ってから本文を保存する。
    // 待つものが無いときは待たずに進める（破棄直前の同期呼び出しでも保存するため）。
    if (deps.hasPendingImages()) await deps.waitForImages();
    if (!dirty || !ed) return;
    const id = deps.getCurrentId();
    const t = deps.getTitle();
    const html = ed.getHTML();
    dirty = false;
    saveState = 'saving';
    const run = (async () => {
      try {
        const saved = await AppService.SaveMemo(deps.getLibraryId(), id, t, html);
        if (!saved) return;
        forgetFailedSave(id);
        if (deps.getCurrentId() === id) {
          deps.onUpdatedAt(saved.updatedAt);
          if (!dirty) saveState = 'saved';
          deps.onSaved(saved);
        } else {
          deps.onSaved(saved);
        }
      } catch (err) {
        // 別のメモを開いた後に古いメモの保存が失敗しても、今のメモの表示は変えない。
        if (deps.getCurrentId() === id) {
          dirty = true;
          saveState = 'error';
        }
        rememberFailedSave({ id, title: t, html }, err);
      }
    })();
    saving = run;
    try {
      await run;
    } finally {
      if (saving === run) saving = null;
    }
  }

  function rememberFailedSave(p: FailedSave, err?: unknown) {
    failedSaves.set(p.id, p);
    // 失敗が続く間は、同じ通知を10秒おきに1回だけにする。
    const now = Date.now();
    if (err !== undefined && now - lastErrorToastAt > 10000) {
      lastErrorToastAt = now;
      deps.onError(errorMessage(err));
    }
    if (destroyed) return;
    scheduleRetry();
  }

  function forgetFailedSave(id: string) {
    if (!failedSaves.delete(id)) return;
    if (failedSaves.size === 0) {
      clearTimeout(retryTimer);
      retryTimer = undefined;
      retryRound = 0;
    }
  }

  function scheduleRetry() {
    clearTimeout(retryTimer);
    retryTimer = setTimeout(() => {
      void retryFailedSaves();
    }, Math.min(30000, 1000 * 2 ** retryRound));
    retryRound++;
  }

  async function retryFailedSaves(): Promise<void> {
    const entries = [...failedSaves.values()];
    for (const p of entries) {
      if (failedSaves.get(p.id) !== p) continue;
      try {
        const saved = await AppService.SaveMemo(deps.getLibraryId(), p.id, p.title, p.html);
        // 再試行中に新しい編集が保存を始めていたら、古い内容では上書きしない。
        if (failedSaves.get(p.id) !== p) continue;
        failedSaves.delete(p.id);
        if (!saved) continue;
        if (deps.getCurrentId() === p.id) {
          deps.onUpdatedAt(saved.updatedAt);
          if (!dirty && saveState === 'error') saveState = 'saved';
        }
        deps.onSaved(saved);
      } catch {
        // まだ失敗した。通知は出し直さず、次の間隔でもう一度試す。
      }
    }
    if (failedSaves.size === 0) {
      retryRound = 0;
      return;
    }
    if (destroyed) return;
    scheduleRetry();
  }

  // 別のメモを読み込んだとき：保存済みの状態に戻す。
  function reset() {
    saveState = 'idle';
    dirty = false;
  }

  function setIdle() {
    saveState = 'idle';
  }

  // 画面を離れるとき。残っている再試行の予約を止める。
  function dispose() {
    destroyed = true;
    clearTimeout(retryTimer);
    retryTimer = undefined;
    failedSaves.clear();
  }

  return {
    get state() {
      return saveState;
    },
    get dirty() {
      return dirty;
    },
    markDirty,
    pause,
    flush,
    reset,
    setIdle,
    dispose,
  };
}

export type MemoSave = ReturnType<typeof createMemoSave>;
