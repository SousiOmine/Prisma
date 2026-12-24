// 画面全体で共有する状態。ロジックは責務ごとのモジュールに分け、
// ここにはリアクティブな値と、非同期処理の番号札だけを置く。

import type {
  Appearance,
  MemoDetail,
  MemoSummary,
  NotebookInfo,
  State,
  TagInfo,
  TrashDetail,
  TrashEntry,
} from '../../bindings/github.com/SousiOmine/Prisma/internal/core/models';
import type { DraggingMemo } from './memoDrag';
import { latest } from './seq';
import type { FlatNotebook, ViewKind } from './types';

/** エディタの保存・外部更新の呼び出し口。EditorPane が export するメソッド。 */
export interface EditorHandle {
  flush?: () => Promise<void>;
  isDirty?: () => boolean;
  applyExternal?: (m: MemoDetail) => boolean;
}

export interface ConfirmRequest {
  title: string;
  message: string;
  details?: string[];
  confirmLabel: string;
  action: () => Promise<void>;
}

export interface PairRequest {
  id: string;
  client: string;
}

export class WorkspaceState {
  appState = $state<State | null>(null);
  booting = $state(true);
  bootError = $state('');

  activeLibraryId = $state('');
  viewKind = $state<ViewKind>('all');
  viewNotebookId = $state('');
  viewTag = $state('');
  tags = $state<TagInfo[]>([]);
  notebooks = $state<NotebookInfo[]>([]);
  memos = $state<MemoSummary[]>([]);
  listLoading = $state(false);
  selectedMemoId = $state('');
  currentMemo = $state<MemoDetail | null>(null);
  memoLoading = $state(false);
  searchQuery = $state('');

  moveTargetId = $state('');
  moveBusy = $state(false);
  // メモ一覧の行をノートブックへドラッグしている間だけ値が入る。
  draggingMemo = $state<DraggingMemo | null>(null);

  trashEntries = $state<TrashEntry[]>([]);
  trashLoading = $state(false);
  trashBusy = $state(false);
  selectedTrashName = $state('');
  currentTrash = $state<TrashDetail | null>(null);

  renameTarget = $state<FlatNotebook | null>(null);
  renameBusy = $state(false);

  appearance = $state<Appearance>({ theme: 'system', accent: '#d64050' });
  imageQuality = $state<'compress' | 'original'>('compress');
  settingsOpen = $state(false);
  version = $state('');
  narrow = $state(false);
  mobileNavOpen = $state(false);

  showLibraryDialog = $state(false);
  confirm = $state<ConfirmRequest | null>(null);
  confirmBusy = $state(false);

  platform = $state('');
  pairRequests = $state<PairRequest[]>([]);
  pairBusy = $state(false);

  focusTitleToken = $state(0);

  // 非同期処理の結果を最新の要求のときだけ反映するための番号札。
  readonly memoSeq = latest();
  readonly listSeq = latest();
  readonly trashListSeq = latest();
  readonly trashOpenSeq = latest();
  readonly notebookDeleteSeq = latest();
  readonly tagListSeq = latest();
}
