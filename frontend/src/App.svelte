<script lang="ts">
  import { onMount } from 'svelte';
  import { Events } from '@wailsio/runtime';
  import { AppService } from '../bindings/github.com/SousiOmine/Prisma';
  import type {
    Appearance,
    LibraryInfo,
    MemoDetail,
    MemoSummary,
    NotebookInfo,
    State,
    TagInfo,
    TrashDetail,
    TrashEntry,
  } from '../bindings/github.com/SousiOmine/Prisma/internal/core/models';
  import ConfirmDialog from './lib/ConfirmDialog.svelte';
  import EditorPane from './lib/EditorPane.svelte';
  import LibraryDialog from './lib/LibraryDialog.svelte';
  import MoveNotebookDialog from './lib/MoveNotebookDialog.svelte';
  import NoteList from './lib/NoteList.svelte';
  import PairDialog from './lib/PairDialog.svelte';
  import RenameNotebookDialog from './lib/RenameNotebookDialog.svelte';
  import SettingsDialog from './lib/SettingsDialog.svelte';
  import Sidebar from './lib/Sidebar.svelte';
  import TrashList from './lib/TrashList.svelte';
  import TrashPane from './lib/TrashPane.svelte';
  import UpdateDialog from './lib/UpdateDialog.svelte';
  import UpdateNotice from './lib/UpdateNotice.svelte';
  import Welcome from './lib/Welcome.svelte';
  import { applyAppearance, applyKeyboardInset, applySafeArea, resolvedDark, watchSystemTheme } from './lib/appearance';
  import { keyboardHeightFromEvent } from './lib/safeArea';
  import { pickAndroidFolder } from './lib/androidFolder';
  import { errorMessage } from './lib/format';
  import type { DraggingMemo } from './lib/memoDrag';
  import { flattenNotebooks, notebookSubtreeIds } from './lib/notebooks';
  import { latest } from './lib/seq';
  import { createToast } from './lib/toast.svelte';
  import { sameTags } from './lib/tags';
  import { summaryOf, type FlatNotebook, type ViewKind } from './lib/types';
  import { createUpdates } from './lib/update.svelte';

  let appState = $state<State | null>(null);
  let booting = $state(true);
  let bootError = $state('');

  let activeLibraryId = $state('');
  let viewKind = $state<ViewKind>('all');
  let viewNotebookId = $state('');
  let viewTag = $state('');
  let tags = $state<TagInfo[]>([]);
  let notebooks = $state<NotebookInfo[]>([]);
  let memos = $state<MemoSummary[]>([]);
  let listLoading = $state(false);
  let selectedMemoId = $state('');
  let currentMemo = $state<MemoDetail | null>(null);
  let memoLoading = $state(false);
  let searchQuery = $state('');
  let moveTargetId = $state('');
  let moveBusy = $state(false);
  // メモ一覧の行をノートブックへドラッグしている間だけ値が入る。
  let draggingMemo = $state<DraggingMemo | null>(null);
  let trashEntries = $state<TrashEntry[]>([]);
  let trashLoading = $state(false);
  let trashBusy = $state(false);
  let selectedTrashName = $state('');
  let currentTrash = $state<TrashDetail | null>(null);
  let renameTarget = $state<FlatNotebook | null>(null);
  let renameBusy = $state(false);

  let appearance = $state<Appearance>({ theme: 'system', accent: '#d64050' });
  let imageQuality = $state<'compress' | 'original'>('compress');
  let imageQualitySeq = 0;
  let settingsOpen = $state(false);
  let version = $state('');
  let narrow = $state(false);
  let mobileNavOpen = $state(false);

  let showLibraryDialog = $state(false);
  let confirm = $state<{
    title: string;
    message: string;
    details?: string[];
    confirmLabel: string;
    action: () => Promise<void>;
  } | null>(null);
  let confirmBusy = $state(false);

  let shareUnsubscribe: (() => void) | undefined;
  let sharedBusy = $state(false);
  let pendingShare = $state<{ text: string; subject?: string } | null>(null);

  let platform = $state('');
  let pairRequests = $state<{ id: string; client: string }[]>([]);
  let pairBusy = $state(false);
  let pairUnsubscribe: (() => void) | undefined;
  let quitUnsubscribe: (() => void) | undefined;
  let libraryChangeUnsubscribe: (() => void) | undefined;
  let keyboardUnsubscribe: (() => void) | undefined;

  let focusTitleToken = $state(0);
  let editorRef = $state.raw<{
    flush?: () => Promise<void>;
    isDirty?: () => boolean;
    applyExternal?: (m: MemoDetail) => boolean;
  } | null>(null);
  let settingsRef = $state.raw<{ back?: () => boolean } | null>(null);

  // 非同期処理の結果を最新の要求のときだけ反映するための番号札。
  const memoSeq = latest();
  const listSeq = latest();
  const trashListSeq = latest();
  const trashOpenSeq = latest();
  const appearanceSeq = latest();
  const notebookDeleteSeq = latest();
  const tagListSeq = latest();

  const toast = createToast();
  const showToast = toast.show;
  const updates = createUpdates({
    flush: () => editorRef?.flush?.(),
    notify: showToast,
    currentVersion: () => version,
  });

  const libraries = $derived(appState?.libraries ?? []);
  const flatNotebooks = $derived.by((): FlatNotebook[] => flattenNotebooks(notebooks));
  const moveTarget = $derived.by(
    () => memos.find((m) => m.id === moveTargetId) ?? (currentMemo?.id === moveTargetId ? currentMemo : null),
  );
  const viewHeading = $derived.by(() => {
    if (viewKind === 'trash') return 'ごみ箱';
    if (searchQuery.trim()) return '検索結果';
    if (viewKind === 'notebook') return notebooks.find((n) => n.id === viewNotebookId)?.name ?? 'ノートブック';
    if (viewKind === 'unfiled') return '未分類';
    if (viewKind === 'tag') return '#' + viewTag;
    return 'すべてのメモ';
  });
  const desktopPlatform = $derived(platform !== '' && platform !== 'android');
  const mobilePane = $derived(narrow ? (mobileNavOpen ? 'sidebar' : currentMemo || currentTrash ? 'editor' : 'list') : '');

  onMount(() => {
    void boot();
    void updates.init();
    void fetchVersion();
    void refreshSafeArea();
    const mq = window.matchMedia('(max-width: 840px)');
    const syncNarrow = () => {
      narrow = mq.matches;
      if (!narrow) mobileNavOpen = false;
    };
    syncNarrow();
    mq.addEventListener('change', syncNarrow);
    const unwatchTheme = watchSystemTheme(() => syncTheme());
    shareUnsubscribe = Events.On('prisma:share', (event) => {
      const data = event.data as { text?: string; subject?: string } | null;
      if (data && typeof data.text === 'string' && data.text.trim()) {
        void applyShare({ text: data.text, subject: typeof data.subject === 'string' ? data.subject : undefined });
      }
    });
    void loadPlatform();
    void loadPendingPairs();
    pairUnsubscribe = Events.On('prisma:pair-request', (event) => addPairRequest(event.data));
    quitUnsubscribe = Events.On('prisma:quit-request', (event) => {
      const data = event.data as { token?: unknown } | null;
      const token = data && typeof data.token === 'string' ? data.token : '';
      void finishQuit(token);
    });
    libraryChangeUnsubscribe = Events.On('prisma:library-changed', (event) => {
      const data = event.data as { libraryId?: unknown } | null;
      if (data && typeof data.libraryId === 'string' && data.libraryId === activeLibraryId) {
        void reloadFromExternalChange();
      }
    });
    // Android ではソフトウェアキーボードが開いても画面が縮まないため、
    // キーボードの高さを画面下の余白に入れ、下部のUIをキーボードの上に保つ。
    keyboardUnsubscribe = Events.On('common:keyboard', (event) => {
      applyKeyboardInset(keyboardHeightFromEvent(event.data));
    });
    window.addEventListener('keydown', onGlobalKey);
    window.addEventListener('focus', onWindowFocus);
    window.addEventListener('resize', refreshSafeArea);
    window.__prismaAndroidBack = androidBack;
    return () => {
      delete window.__prismaAndroidBack;
      toast.dispose();
      updates.dispose();
      shareUnsubscribe?.();
      pairUnsubscribe?.();
      quitUnsubscribe?.();
      libraryChangeUnsubscribe?.();
      keyboardUnsubscribe?.();
      mq.removeEventListener('change', syncNarrow);
      unwatchTheme();
      window.removeEventListener('keydown', onGlobalKey);
      window.removeEventListener('focus', onWindowFocus);
      window.removeEventListener('resize', refreshSafeArea);
      clearTimeout(searchTimer);
      clearTimeout(focusTimer);
    };
  });

  $effect(() => {
    syncTheme();
  });

  // Android の戻る操作。開いているダイアログやメニューを閉じ、サイドバー →
  // エディタ → 一覧の順に戻る。どれも当てはまらないときは 'unhandled' を返し、
  // ネイティブ側の既定動作（アプリを閉じる）に任せる。
  function androidBack(): 'handled' | 'unhandled' {
    if (settingsOpen) {
      if (settingsRef?.back?.()) return 'handled';
      settingsOpen = false;
      return 'handled';
    }
    if (showLibraryDialog) {
      showLibraryDialog = false;
      return 'handled';
    }
    if (renameTarget) {
      if (!renameBusy) renameTarget = null;
      return 'handled';
    }
    if (confirm) {
      if (!confirmBusy) confirm = null;
      return 'handled';
    }
    if (updates.dialogOpen) {
      updates.closeDialog();
      return 'handled';
    }
    if (pairRequests.length) {
      if (!pairBusy) void answerPair(false);
      return 'handled';
    }
    if (moveTargetId) {
      if (!moveBusy) moveTargetId = '';
      return 'handled';
    }

    // 子コンポーネントのメニューやダイアログは Escape で閉じる。
    const esc = new KeyboardEvent('keydown', { key: 'Escape', code: 'Escape', bubbles: true, cancelable: true });
    document.dispatchEvent(esc);
    if (esc.defaultPrevented) return 'handled';

    if (narrow && mobileNavOpen) {
      mobileNavOpen = false;
      return 'handled';
    }
    if (currentTrash) {
      closeMobileTrash();
      return 'handled';
    }
    if (currentMemo) {
      void closeMobileEditor();
      return 'handled';
    }
    if (searchQuery.trim()) {
      handleQuery('');
      return 'handled';
    }
    if (viewKind !== 'all') {
      void handleSelectView(activeLibraryId, 'all');
      return 'handled';
    }
    return 'unhandled';
  }

  function syncTheme() {
    applyAppearance(appearance);
    const dark = resolvedDark(appearance.theme);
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
      version = await AppService.Version();
    } catch {
      // バージョンが取れなくても設定画面は開ける。
    }
  }

  // 画面にモーダルが開いているか。戻る操作とキー操作で同じ判定を使う。
  function hasOpenDialog(): boolean {
    return (
      settingsOpen ||
      showLibraryDialog ||
      !!renameTarget ||
      !!confirm ||
      updates.dialogOpen ||
      pairRequests.length > 0 ||
      !!moveTargetId
    );
  }

  function onGlobalKey(e: KeyboardEvent) {
    const mod = e.metaKey || e.ctrlKey;
    if (mod && !e.shiftKey && !e.altKey && e.key.toLowerCase() === 'n') {
      e.preventDefault();
      if (appState && !hasOpenDialog()) void newMemo();
    }
  }

  async function boot() {
    try {
      appState = await AppService.GetState();
      if (appState.appearance) appearance = appState.appearance;
      if (appState.editor?.imageQuality === 'original') imageQuality = 'original';
      else imageQuality = 'compress';
      const libs = appState.libraries ?? [];
      if (libs.length) {
        const saved = localStorage.getItem('prisma.lastLibrary') ?? '';
        const pick =
          libs.find((l) => l.id === saved && !l.missing) ??
          libs.find((l) => !l.missing) ??
          libs[0];
        await activateLibrary(pick.id);
      }
    } catch (err) {
      bootError = errorMessage(err);
    } finally {
      booting = false;
    }
  }

  // ライブラリやビューを切り替えるときの、表示中の状態をまとめて捨てる。
  // 進行中の読み込みは番号札を進めて無効にし、後から届いた結果を捨てる。
  function resetViewState(opts: { kind?: ViewKind; notebookId?: string; clearMemos?: boolean; clearTrash?: boolean } = {}) {
    viewKind = opts.kind ?? 'all';
    viewNotebookId = opts.notebookId ?? '';
    viewTag = '';
    tags = [];
    searchQuery = '';
    selectedMemoId = '';
    currentMemo = null;
    memoLoading = false;
    notebooks = [];
    if (opts.clearMemos) memos = [];
    if (opts.clearTrash) {
      trashEntries = [];
      selectedTrashName = '';
      currentTrash = null;
    }
    memoSeq.invalidate();
    listSeq.invalidate();
    listLoading = false;
    trashListSeq.invalidate();
    trashOpenSeq.invalidate();
    notebookDeleteSeq.invalidate();
    tagListSeq.invalidate();
    renameTarget = null;
    renameBusy = false;
    draggingMemo = null;
  }

  async function activateLibrary(id: string) {
    activeLibraryId = id;
    localStorage.setItem('prisma.lastLibrary', id);
    resetViewState({ clearMemos: true, clearTrash: true });
    await refreshLibrary();
    flushPendingShare();
  }

  async function refreshLibrary() {
    const lib = activeLibraryId;
    if (!lib) return;
    try {
      const res = await AppService.RefreshLibrary(lib);
      if (res.errors?.length) console.warn('RefreshLibrary:', res.errors);
    } catch (err) {
      showToast(errorMessage(err));
    }
    if (lib !== activeLibraryId) return;
    await Promise.all([loadNotebooks(), loadCurrentView(), loadTags()]);
    await reloadCurrentMemoIfChanged();
  }

  // フォルダが外部で変わったときの反映。一覧とノートブックを取り直し、
  // 開いているメモは未編集のときだけ読み直す。
  async function reloadFromExternalChange() {
    const lib = activeLibraryId;
    if (!lib) return;
    await Promise.all([loadNotebooks(), loadCurrentView(), loadTags()]);
    if (lib !== activeLibraryId) return;
    if (viewKind === 'notebook' && !notebooks.some((n) => n.id === viewNotebookId)) {
      viewKind = 'all';
      viewNotebookId = '';
      await loadMemos();
    }
    await reloadCurrentMemoIfChanged();
  }

  async function reloadCurrentMemoIfChanged() {
    const lib = activeLibraryId;
    const id = selectedMemoId;
    if (!lib || !id || !currentMemo) return;
    const seq = memoSeq.peek();
    const curBefore = currentMemo;
    let d: MemoDetail | null;
    try {
      d = await AppService.GetMemo(lib, id);
    } catch (err) {
      if (!memoSeq.isCurrent(seq) || selectedMemoId !== id || lib !== activeLibraryId) return;
      if (editorRef?.isDirty?.()) return;
      memoSeq.invalidate();
      selectedMemoId = '';
      currentMemo = null;
      memoLoading = false;
      showToast('開いていたメモが見つからなくなりました');
      return;
    }
    if (!d || !memoSeq.isCurrent(seq) || selectedMemoId !== id || lib !== activeLibraryId) return;
    // 待っている間に保存や別の再読込で currentMemo が入れ替わっていたら、
    // 古い読み取りは捨てる。updatedAt は秒単位なので同一秒の保存は検出できない。
    const cur = currentMemo;
    if (!cur || cur !== curBefore || cur.id !== d.id) return;
    if (
      cur.updatedAt === d.updatedAt &&
      cur.title === d.title &&
      cur.bodyHtml === d.bodyHtml &&
      sameTags(cur.tags, d.tags)
    )
      return;
    if (editorRef?.applyExternal?.(d)) {
      currentMemo = d;
    } else if (editorRef?.isDirty?.()) {
      showToast('別のウィンドウでこのメモが更新されました');
    }
  }

  async function loadNotebooks(): Promise<boolean> {
    const lib = activeLibraryId;
    if (!lib) {
      notebooks = [];
      return false;
    }
    try {
      const nbs = (await AppService.ListNotebooks(lib)) ?? [];
      if (lib === activeLibraryId) notebooks = nbs;
      return true;
    } catch (err) {
      showToast(errorMessage(err));
      return false;
    }
  }

  // サイドバーのタグ一覧。表示中のタグが無くなったら「すべてのメモ」に戻す。
  async function loadTags() {
    const lib = activeLibraryId;
    if (!lib) {
      tags = [];
      return;
    }
    const seq = tagListSeq.begin();
    let res: TagInfo[];
    try {
      res = (await AppService.ListTags(lib)) ?? [];
    } catch (err) {
      if (tagListSeq.isCurrent(seq) && lib === activeLibraryId) showToast(errorMessage(err));
      return;
    }
    if (!tagListSeq.isCurrent(seq) || lib !== activeLibraryId) return;
    tags = res;
    if (viewKind === 'tag' && !res.some((t) => t.name === viewTag)) {
      viewKind = 'all';
      viewTag = '';
      searchQuery = '';
      await loadMemos();
    }
  }

  async function loadMemos() {
    const lib = activeLibraryId;
    if (!lib) {
      memos = [];
      return;
    }
    const seq = listSeq.begin();
    listLoading = true;
    try {
      const q = searchQuery.trim();
      let res: MemoSummary[];
      if (q) {
        res = (await AppService.Search(lib, q, 100)) ?? [];
      } else {
        const filter =
          viewKind === 'notebook'
            ? { notebookId: viewNotebookId, unfiled: false, includeSub: true, tag: '' }
            : viewKind === 'unfiled'
              ? { notebookId: '', unfiled: true, includeSub: false, tag: '' }
              : viewKind === 'tag'
                ? { notebookId: '', unfiled: false, includeSub: false, tag: viewTag }
                : { notebookId: '', unfiled: false, includeSub: false, tag: '' };
        res = (await AppService.ListMemos(lib, filter)) ?? [];
      }
      if (listSeq.isCurrent(seq)) memos = res;
    } catch (err) {
      if (listSeq.isCurrent(seq)) showToast(errorMessage(err));
    } finally {
      if (listSeq.isCurrent(seq)) listLoading = false;
    }
  }

  async function loadTrash() {
    const lib = activeLibraryId;
    if (!lib) {
      trashEntries = [];
      return;
    }
    const seq = trashListSeq.begin();
    trashLoading = true;
    try {
      const res = (await AppService.ListTrash(lib)) ?? [];
      if (!trashListSeq.isCurrent(seq)) return;
      trashEntries = res;
      if (selectedTrashName && !res.some((e) => e.name === selectedTrashName)) {
        closeMobileTrash();
      }
    } catch (err) {
      if (trashListSeq.isCurrent(seq)) showToast(errorMessage(err));
    } finally {
      if (trashListSeq.isCurrent(seq)) trashLoading = false;
    }
  }

  async function loadCurrentView() {
    if (viewKind === 'trash') {
      await loadTrash();
    } else {
      await loadMemos();
    }
  }

  async function selectTrash(name: string) {
    if (name === selectedTrashName) return;
    const lib = activeLibraryId;
    if (!lib) return;
    const seq = trashOpenSeq.begin();
    selectedTrashName = name;
    try {
      const d = await AppService.GetTrash(lib, name);
      if (!trashOpenSeq.isCurrent(seq) || selectedTrashName !== name) return;
      currentTrash = d;
    } catch (err) {
      if (!trashOpenSeq.isCurrent(seq) || selectedTrashName !== name) return;
      selectedTrashName = '';
      currentTrash = null;
      showToast(errorMessage(err));
    }
  }

  function closeMobileTrash() {
    trashOpenSeq.invalidate();
    selectedTrashName = '';
    currentTrash = null;
  }

  function restoreCurrentTrash() {
    if (currentTrash) void restoreTrash(currentTrash.name);
  }

  function deleteCurrentTrash() {
    if (currentTrash) askDeleteTrashEntry(currentTrash);
  }

  async function restoreTrash(name: string) {
    const lib = activeLibraryId;
    if (!lib || trashBusy) return;
    trashBusy = true;
    try {
      const d = await AppService.RestoreTrash(lib, name);
      if (lib !== activeLibraryId) return;
      trashEntries = trashEntries.filter((e) => e.name !== name);
      if (selectedTrashName === name) closeMobileTrash();
      showToast(d?.title ? `「${d.title}」を元に戻しました` : 'メモを元に戻しました');
    } catch (err) {
      if (lib === activeLibraryId) showToast(errorMessage(err));
    } finally {
      if (lib === activeLibraryId) {
        void loadNotebooks();
        void loadTags();
        await loadTrash();
      }
      trashBusy = false;
    }
  }

  function askDeleteTrashEntry(entry: TrashEntry) {
    const lib = activeLibraryId;
    if (!lib) return;
    confirm = {
      title: 'メモを完全に削除',
      message: `「${entry.title || '無題'}」を完全に削除します。元に戻せません。`,
      confirmLabel: '完全に削除',
      action: async () => {
        await AppService.DeleteTrashEntry(lib, entry.name);
        trashEntries = trashEntries.filter((e) => e.name !== entry.name);
        if (selectedTrashName === entry.name) closeMobileTrash();
        showToast('メモを完全に削除しました');
        await loadTrash();
      },
    };
  }

  function askEmptyTrash() {
    const lib = activeLibraryId;
    if (!lib || trashEntries.length === 0) return;
    const count = trashEntries.length;
    confirm = {
      title: 'ごみ箱を空にする',
      message: `ごみ箱にある${count}件のメモを完全に削除します。元に戻せません。`,
      confirmLabel: '空にする',
      action: async () => {
        await AppService.EmptyTrash(lib);
        trashOpenSeq.invalidate();
        selectedTrashName = '';
        currentTrash = null;
        trashEntries = [];
        showToast('ごみ箱を空にしました');
        await loadTrash();
      },
    };
  }

  let searchTimer: ReturnType<typeof setTimeout> | undefined;
  function handleQuery(q: string) {
    searchQuery = q;
    clearTimeout(searchTimer);
    searchTimer = setTimeout(() => {
      void loadMemos();
    }, 150);
  }

  async function handleSelectView(libraryId: string, kind: ViewKind, notebookId = '', tag = '') {
    await editorRef?.flush?.();
    clearTimeout(searchTimer);
    notebookDeleteSeq.invalidate();
    mobileNavOpen = false;
    if (libraryId !== activeLibraryId) {
      activeLibraryId = libraryId;
      localStorage.setItem('prisma.lastLibrary', libraryId);
      toast.clear();
      resetViewState({ kind, notebookId, clearTrash: true });
      viewTag = kind === 'tag' ? tag : '';
      await refreshLibrary();
      return;
    }
    const nextTrash = kind === 'trash';
    if (nextTrash) {
      memoSeq.invalidate();
      selectedMemoId = '';
      currentMemo = null;
      memoLoading = false;
      if (viewKind !== 'trash') closeMobileTrash();
    } else if (viewKind === 'trash') {
      closeMobileTrash();
    }
    viewKind = kind;
    viewNotebookId = notebookId;
    viewTag = kind === 'tag' ? tag : '';
    searchQuery = '';
    if (nextTrash) {
      await loadTrash();
    } else {
      await loadMemos();
    }
  }

  async function selectMemo(id: string) {
    if (id === selectedMemoId) return;
    const seq = memoSeq.begin();
    await editorRef?.flush?.();
    if (!memoSeq.isCurrent(seq)) return;
    selectedMemoId = id;
    memoLoading = true;
    try {
      const d = await AppService.GetMemo(activeLibraryId, id);
      if (!memoSeq.isCurrent(seq)) return;
      if (d) {
        currentMemo = d;
      } else if (selectedMemoId === id) {
        // 一覧が古くて、外部で消されたメモを選んだとき。開いていたメモに戻す。
        selectedMemoId = currentMemo?.id ?? '';
        showToast('メモが見つからなくなりました');
      }
    } catch (err) {
      if (!memoSeq.isCurrent(seq)) return;
      if (selectedMemoId === id) selectedMemoId = currentMemo?.id ?? '';
      showToast(errorMessage(err));
    } finally {
      if (memoSeq.isCurrent(seq)) memoLoading = false;
    }
  }

  // 共有メニューから渡されたテキストや URL を 1 件のメモにする。URL なら
  // ページの本文と画像を Go 側で取得して保存する。
  async function applyShare(input: { text: string; subject?: string }) {
    if (sharedBusy) return;
    if (!appState || !activeLibraryId) {
      pendingShare = input;
      showToast('ライブラリを作ると共有された内容を保存します');
      return;
    }
    pendingShare = null;
    sharedBusy = true;
    showToast('共有された内容をメモにしています…');
    try {
      const notebookId = viewKind === 'notebook' ? viewNotebookId : '';
      const d = await AppService.ClipShared(activeLibraryId, notebookId, input.text, input.subject ?? '');
      if (!d) return;
      if (viewKind === 'trash') {
        viewKind = 'all';
        viewNotebookId = '';
        viewTag = '';
        searchQuery = '';
        closeMobileTrash();
      } else if (viewKind === 'tag') {
        viewKind = 'all';
        viewTag = '';
      }
      if (searchQuery.trim()) searchQuery = '';
      await loadMemos();
      selectedMemoId = d.id;
      currentMemo = d;
      memoSeq.invalidate();
      memoLoading = false;
      showToast('共有された内容をメモにしました');
      void loadNotebooks();
    } catch (err) {
      showToast(errorMessage(err));
    } finally {
      sharedBusy = false;
    }
  }

  function flushPendingShare() {
    if (!pendingShare || !activeLibraryId) return;
    const p = pendingShare;
    pendingShare = null;
    void applyShare(p);
  }

  async function newMemo() {
    const lib = activeLibraryId;
    if (!lib || viewKind === 'trash') return;
    await editorRef?.flush?.();
    const notebookId = viewKind === 'notebook' ? viewNotebookId : '';
    try {
      let d = await AppService.CreateMemo(lib, notebookId);
      if (!d) return;
      if (viewKind === 'tag' && viewTag) {
        try {
          const tagged = await AppService.SetMemoTags(lib, d.id, [viewTag]);
          if (tagged) d = tagged;
          void loadTags();
        } catch (err) {
          showToast(errorMessage(err));
        }
      }
      if (searchQuery.trim()) {
        searchQuery = '';
        await loadMemos();
      }
      // タグビューでタグ付けに失敗したメモは、この一覧には出さない。
      if (viewKind !== 'tag' || (d.tags ?? []).includes(viewTag)) {
        memos = [summaryOf(d), ...memos.filter((m) => m.id !== d.id)];
      }
      selectedMemoId = d.id;
      currentMemo = d;
      memoSeq.invalidate();
      memoLoading = false;
      focusTitleToken++;
      void loadNotebooks();
    } catch (err) {
      showToast(errorMessage(err));
    }
  }

  async function duplicateMemo(id: string) {
    const lib = activeLibraryId;
    if (!lib) return;
    await editorRef?.flush?.();
    try {
      const d = await AppService.DuplicateMemo(lib, id);
      if (!d) return;
      memos = [summaryOf(d), ...memos.filter((m) => m.id !== d.id)];
      selectedMemoId = d.id;
      currentMemo = d;
      memoSeq.invalidate();
      memoLoading = false;
      showToast('メモのコピーを作成しました');
      void loadNotebooks();
      void loadTags();
    } catch (err) {
      showToast(errorMessage(err));
    }
  }

  function openMoveDialog(id: string) {
    moveTargetId = id;
  }

  function closeMoveDialog() {
    if (!moveBusy) moveTargetId = '';
  }

  async function moveMemoById(id: string, targetNotebookId: string): Promise<MemoDetail | null> {
    const lib = activeLibraryId;
    if (!lib || !id) return null;
    await editorRef?.flush?.();
    if (lib !== activeLibraryId) return null;
    const d = await AppService.MoveMemo(lib, id, targetNotebookId);
    if (!d || lib !== activeLibraryId) return null;
    if (currentMemo?.id === id) currentMemo = d;
    return d;
  }

  async function moveMemoToNotebook(targetNotebookId: string) {
    const id = moveTargetId;
    if (!id || moveBusy) return;
    moveBusy = true;
    try {
      const d = await moveMemoById(id, targetNotebookId);
      if (!d) return;
      moveTargetId = '';
      showToast('メモを移動しました');
      await Promise.all([loadMemos(), loadNotebooks()]);
    } catch (err) {
      showToast(errorMessage(err));
    } finally {
      moveBusy = false;
    }
  }

  // メモ一覧の行をドラッグし始めたとき。どこから来たメモかを覚える。
  function beginMemoDrag(id: string) {
    const m = memos.find((x) => x.id === id) ?? (currentMemo?.id === id ? currentMemo : null);
    if (!m) return;
    draggingMemo = { id, notebookId: m.notebookId ?? '' };
  }

  function endMemoDrag() {
    draggingMemo = null;
  }

  // サイドバーのノートブックへメモをドロップしたとき。空文字は未分類。
  async function dropMemoOnNotebook(memoId: string, targetNotebookId: string) {
    draggingMemo = null;
    if (moveBusy) return;
    // ドロップ時点の所属で判定し直す。ドラッグ中に外部で移動されていても正しく扱う。
    const m = memos.find((x) => x.id === memoId) ?? (currentMemo?.id === memoId ? currentMemo : null);
    if (!m || (m.notebookId ?? '') === targetNotebookId) return;
    moveBusy = true;
    try {
      const d = await moveMemoById(memoId, targetNotebookId);
      if (!d) return;
      showToast('メモを移動しました');
      await Promise.all([loadMemos(), loadNotebooks()]);
    } catch (err) {
      showToast(errorMessage(err));
    } finally {
      moveBusy = false;
    }
  }

  // サイドバーのごみ箱へメモをドロップしたとき。
  function dropMemoOnTrash(memoId: string) {
    draggingMemo = null;
    const m = memos.find((x) => x.id === memoId) ?? (currentMemo?.id === memoId ? currentMemo : null);
    if (!m) return;
    void handleTrash(memoId);
  }

  async function changeAppearance(next: Appearance) {
    const seq = appearanceSeq.begin();
    const prev = appearance;
    appearance = next;
    try {
      const saved = await AppService.SetAppearance(next.theme, next.accent);
      if (appearanceSeq.isCurrent(seq) && saved) appearance = saved;
    } catch (err) {
      if (appearanceSeq.isCurrent(seq)) appearance = prev;
      showToast(errorMessage(err));
    }
  }

  async function changeImageQuality(next: 'compress' | 'original') {
    const seq = ++imageQualitySeq;
    const prev = imageQuality;
    imageQuality = next;
    try {
      const saved = await AppService.SetImageQuality(next);
      if (seq === imageQualitySeq && saved) {
        imageQuality = saved.imageQuality === 'original' ? 'original' : 'compress';
      }
    } catch (err) {
      if (seq === imageQualitySeq) imageQuality = prev;
      showToast(errorMessage(err));
    }
  }

  async function closeMobileEditor() {
    await editorRef?.flush?.();
    memoSeq.invalidate();
    selectedMemoId = '';
    currentMemo = null;
    memoLoading = false;
  }

  function handleSaved(d: MemoDetail) {
    memos = memos.map((m) =>
      m.id === d.id
        ? { ...m, title: d.title, snippet: d.snippet, updatedAt: d.updatedAt, tags: d.tags ?? [] }
        : m,
    );
    // 自分の保存を「外部からの変更」と取り違えないよう、手元の値も揃える。
    if (currentMemo && currentMemo.id === d.id) currentMemo = d;
  }

  // エディタでタグを変えたとき。件数とサイドバーのタグ一覧を揃える。
  function handleTagsChanged(d: MemoDetail) {
    const nextTags = d.tags ?? [];
    memos = memos.map((m) =>
      m.id === d.id ? { ...m, tags: nextTags, updatedAt: d.updatedAt } : m,
    );
    if (currentMemo && currentMemo.id === d.id) {
      currentMemo = { ...currentMemo, tags: nextTags, updatedAt: d.updatedAt };
    }
    void loadTags();
    // タグビューでは、タグを外したメモが消え、付け直したメモが戻るよう
    // 一覧を取り直す。検索中は検索結果をそのままにする。
    if (viewKind === 'tag' && !searchQuery.trim()) void loadMemos();
  }

  async function handleTrash(id: string) {
    memoSeq.invalidate();
    memoLoading = false;
    const lib = activeLibraryId;
    try {
      await editorRef?.flush?.();
      const trashName = await AppService.TrashMemo(lib, id);
      if (lib !== activeLibraryId) return;
      memos = memos.filter((m) => m.id !== id);
      memoLoading = false;
      if (selectedMemoId === id || currentMemo?.id === id) {
        selectedMemoId = '';
        currentMemo = null;
      }
      if (trashName) {
        showToast('メモをゴミ箱に移動しました', {
          label: '元に戻す',
          run: () => undoTrash(lib, trashName),
        });
      } else {
        showToast('メモをゴミ箱に移動しました');
      }
      void loadNotebooks();
      void loadTags();
    } catch (err) {
      showToast(errorMessage(err));
    }
  }

  async function undoTrash(lib: string, name: string) {
    try {
      const d = await AppService.RestoreTrash(lib, name);
      const msg = d?.title ? `「${d.title}」を元に戻しました` : 'メモを元に戻しました';
      if (lib !== activeLibraryId) {
        showToast(msg);
        return;
      }
      if (selectedTrashName === name) closeMobileTrash();
      showToast(msg);
      await Promise.all([loadNotebooks(), loadCurrentView(), loadTags()]);
    } catch (err) {
      if (lib === activeLibraryId) {
        showToast(errorMessage(err));
        void loadNotebooks();
        await loadCurrentView();
        void loadTags();
      }
    }
  }

  async function createNotebook(libraryId: string, parentId: string, name: string): Promise<boolean> {
    try {
      await AppService.CreateNotebook(libraryId, parentId, name);
      await loadNotebooks();
      return true;
    } catch (err) {
      showToast(errorMessage(err));
      return false;
    }
  }

  function openRenameNotebook(nb: FlatNotebook) {
    renameBusy = false;
    renameTarget = nb;
  }

  async function renameNotebook(name: string) {
    const target = renameTarget;
    const lib = activeLibraryId;
    if (!target || !lib) return;
    renameBusy = true;
    try {
      await editorRef?.flush?.();
      await AppService.RenameNotebook(lib, target.id, name);
      renameTarget = null;
      if (lib !== activeLibraryId) return;
      const loaded = await loadNotebooks();
      if (!loaded) return;
      if (viewKind === 'notebook' && !notebooks.some((n) => n.id === viewNotebookId)) {
        viewKind = 'all';
        viewNotebookId = '';
        searchQuery = '';
        await loadMemos();
      }
      const openMemo = currentMemo;
      if (openMemo && openMemo.notebookId && !notebooks.some((n) => n.id === openMemo.notebookId)) {
        memoSeq.invalidate();
        selectedMemoId = '';
        currentMemo = null;
        memoLoading = false;
      }
      showToast('ノートブックの名前を変更しました');
    } finally {
      renameBusy = false;
    }
  }

  async function deleteNotebook(nb: FlatNotebook, allowedOthers: string[] | null) {
    const lib = activeLibraryId;
    if (!lib) return;
    const affected = notebookSubtreeIds(notebooks, nb.id);
    try {
      await editorRef?.flush?.();
      const count = await AppService.DeleteNotebook(lib, nb.id, allowedOthers);
      if (lib !== activeLibraryId) return;
      if (viewKind === 'notebook' && affected.has(viewNotebookId)) {
        viewKind = 'all';
        viewNotebookId = '';
        searchQuery = '';
      }
      if (currentMemo && affected.has(currentMemo.notebookId)) {
        memoSeq.invalidate();
        selectedMemoId = '';
        currentMemo = null;
        memoLoading = false;
      }
      showToast(
        count > 0
          ? `ノートブックを削除し、${count}件のメモをゴミ箱に移動しました`
          : 'ノートブックを削除しました',
      );
    } catch (err) {
      showToast(errorMessage(err));
    } finally {
      if (lib === activeLibraryId) {
        await loadNotebooks();
        void loadTags();
        if (viewKind === 'notebook' && !notebooks.some((n) => n.id === viewNotebookId)) {
          viewKind = 'all';
          viewNotebookId = '';
          searchQuery = '';
        }
        const openMemo = currentMemo;
        if (openMemo && openMemo.notebookId && !notebooks.some((n) => n.id === openMemo.notebookId)) {
          memoSeq.invalidate();
          selectedMemoId = '';
          currentMemo = null;
          memoLoading = false;
        }
        if (viewKind === 'trash') await loadTrash();
        else await loadMemos();
      }
    }
  }

  // 確認文にパスを出すとき、改行や双方向制御文字で見た目が変わらないようにする。
  function displayPath(p: string): string {
    return p.replace(/[\u0000-\u001f\u007f-\u009f\u061c\u200b-\u200f\u2028\u2029\u202a-\u202e\u2060-\u2064\u2066-\u2069\ufeff]/g, '\ufffd');
  }

  async function askDeleteNotebook(nb: FlatNotebook) {
    const lib = activeLibraryId;
    if (!lib || confirm || confirmBusy) return;
    const seq = notebookDeleteSeq.begin();
    let info;
    try {
      info = await AppService.GetNotebookDeleteInfo(lib, nb.id);
    } catch (err) {
      if (notebookDeleteSeq.isCurrent(seq)) showToast(errorMessage(err));
      return;
    }
    if (!notebookDeleteSeq.isCurrent(seq) || lib !== activeLibraryId || !info || confirm || confirmBusy) return;
    const rawOthers = info.others ?? [];
    if (rawOthers.length === 0) {
      confirm = {
        title: 'ノートブックを削除',
        message: `「${displayPath(nb.name)}」とサブノートブックを削除します。中のメモはゴミ箱に移動します。`,
        confirmLabel: '削除',
        action: async () => {
          await deleteNotebook(nb, null);
        },
      };
      return;
    }
    confirm = {
      title: 'ノートブックを削除',
      message: [
        `「${displayPath(nb.name)}」とサブノートブックを削除します。`,
        info.memos > 0 ? `中のメモ ${info.memos} 件はゴミ箱に移動します。` : '中のメモはありません。',
        `メモ以外のファイルやフォルダが ${rawOthers.length} 件あり、これらも削除されます。`,
      ].join('\n'),
      details: rawOthers.map(displayPath),
      confirmLabel: '削除',
      action: async () => {
        await deleteNotebook(nb, rawOthers);
      },
    };
  }


  function askRemoveLibrary(lib: LibraryInfo) {
    confirm = {
      title: 'ライブラリを一覧から外す',
      message: `「${lib.name}」を Prisma の一覧から外します。フォルダとメモはそのまま残ります。`,
      confirmLabel: '外す',
      action: async () => {
        await AppService.RemoveLibrary(lib.id);
        appState = await AppService.GetState();
        if (activeLibraryId === lib.id) {
          const next = (appState.libraries ?? []).find((l) => !l.missing) ?? (appState.libraries ?? [])[0];
          if (next) {
            await activateLibrary(next.id);
          } else {
            activeLibraryId = '';
            resetViewState({ clearMemos: true, clearTrash: true });
          }
        }
      },
    };
  }

  async function runConfirm() {
    const c = confirm;
    if (!c || confirmBusy) return;
    confirmBusy = true;
    try {
      await c.action();
    } catch (err) {
      showToast(errorMessage(err));
    } finally {
      confirmBusy = false;
      confirm = null;
    }
  }

  async function finishAddLibrary(lib: LibraryInfo) {
    appState = await AppService.GetState();
    showLibraryDialog = false;
    await activateLibrary(lib.id);
  }

  async function openExistingLibrary(): Promise<LibraryInfo | null> {
    if (!platform) await loadPlatform();
    if (platform === 'android') {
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
    appState = await AppService.GetState();
    await activateLibrary(lib.id);
  }

  async function welcomeOpenExisting() {
    const lib = await openExistingLibrary();
    if (!lib) return;
    appState = await AppService.GetState();
    await activateLibrary(lib.id);
  }

  let lastFocusRefresh = 0;
  let focusTimer: ReturnType<typeof setTimeout> | undefined;
  function onWindowFocus() {
    if (booting || !activeLibraryId) return;
    const now = Date.now();
    if (now - lastFocusRefresh < 1200) return;
    lastFocusRefresh = now;
    focusTimer = setTimeout(() => {
      focusTimer = undefined;
      void (async () => {
        // 先に保存すると外部の変更を上書きするので、読み直してから判断する。
        if (activeLibraryId) await refreshLibrary();
      })();
    }, 150);
  }

  async function loadPlatform() {
    try {
      platform = await AppService.Platform();
    } catch {
      // 取得できなくても画面は動かす。
    }
  }

  function addPairRequest(data: unknown) {
    const d = data as { id?: unknown; client?: unknown } | null;
    if (!d || typeof d.id !== 'string' || !d.id) return;
    if (pairRequests.some((p) => p.id === d.id)) return;
    const client = typeof d.client === 'string' && d.client ? d.client : 'ブラウザ拡張';
    pairRequests = [...pairRequests, { id: d.id, client }];
  }

  async function loadPendingPairs() {
    try {
      const pending = (await AppService.PendingPairRequests()) ?? [];
      for (const p of pending) addPairRequest(p);
    } catch {
      // ブラウザ連携が無い環境では何もしない。
    }
  }

  async function answerPair(allow: boolean) {
    const req = pairRequests[0];
    if (!req || pairBusy) return;
    pairBusy = true;
    try {
      await AppService.AnswerPairRequest(req.id, allow);
    } catch (err) {
      showToast(errorMessage(err));
    } finally {
      pairRequests = pairRequests.slice(1);
      pairBusy = false;
    }
  }

  // 終了要求を受けたら、このウィンドウの未保存内容を保存してから応答する。
  // すべてのウィンドウが応答するとバックエンドが終了する。
  async function finishQuit(token: string) {
    try {
      await editorRef?.flush?.();
    } catch {
      // 保存できなくても終了は続ける。
    }
    try {
      await AppService.QuitReady(token);
    } catch {
      // 失敗してもバックエンドのタイムアウトで終了する。
    }
  }

  async function requestQuit() {
    try {
      await AppService.RequestQuit();
    } catch (err) {
      showToast(errorMessage(err));
    }
  }
</script>

{#if booting}
  <div class="boot">読み込み中…</div>
{:else if bootError}
  <div class="boot error" role="alert">{bootError}</div>
{:else if !appState || libraries.length === 0}
  <Welcome
    defaultParent={appState?.defaultLibraryParent ?? ''}
    onCreate={welcomeCreate}
    onOpenExisting={welcomeOpenExisting}
    android={platform === 'android'}
  />
{:else}
  <div class="app-shell" class:narrow data-pane={mobilePane}>
    <Sidebar
      {appState}
      {activeLibraryId}
      notebooks={flatNotebooks}
      {viewKind}
      {viewNotebookId}
      {viewTag}
      {tags}
      onSelect={handleSelectView}
      onOpenAddLibrary={() => (showLibraryDialog = true)}
      onRemoveLibrary={askRemoveLibrary}
      onCreateNotebook={createNotebook}
      onRenameNotebook={openRenameNotebook}
      onDeleteNotebook={askDeleteNotebook}
      onOpenSettings={() => (settingsOpen = true)}
      draggingMemo={draggingMemo}
      onDropMemo={dropMemoOnNotebook}
      onDropTrash={dropMemoOnTrash}
      {narrow}
      onCloseNav={() => (mobileNavOpen = false)}
    >
      {#snippet footer()}
        {#if updates.notice}
          <UpdateNotice update={updates.notice} onclick={() => updates.openDialog()} />
        {/if}
      {/snippet}
    </Sidebar>
    {#if viewKind === 'trash'}
      <TrashList
        entries={trashEntries}
        selectedName={selectedTrashName}
        loading={trashLoading}
        onSelect={selectTrash}
        onRestore={restoreTrash}
        onDelete={askDeleteTrashEntry}
        onEmpty={askEmptyTrash}
        {narrow}
        onMenu={() => (mobileNavOpen = true)}
      />
    {:else}
      <NoteList
        {memos}
        selectedId={selectedMemoId}
        heading={viewHeading}
        query={searchQuery}
        loading={listLoading}
        onSelect={selectMemo}
        onNew={newMemo}
        onQuery={handleQuery}
        onDuplicate={duplicateMemo}
        onMove={openMoveDialog}
        onTrash={handleTrash}
        draggingId={draggingMemo?.id ?? ''}
        onDragStart={beginMemoDrag}
        onDragEnd={endMemoDrag}
        {narrow}
        onMenu={() => (mobileNavOpen = true)}
      />
    {/if}
    {#if viewKind === 'trash'}
      {#if currentTrash}
        {#key currentTrash.name}
          <TrashPane
            entry={currentTrash}
            {narrow}
            busy={trashBusy}
            onRestore={restoreCurrentTrash}
            onDelete={deleteCurrentTrash}
            onBack={closeMobileTrash}
          />
        {/key}
      {:else}
        <main class="editor-empty">
          <div class="editor-empty-inner">
            <p class="empty-title">ごみ箱のメモを選択してください</p>
            <p class="empty-hint">元に戻すか、完全に削除できます。</p>
          </div>
        </main>
      {/if}
    {:else if currentMemo}
      <EditorPane
        bind:this={editorRef}
        memo={currentMemo}
        libraryId={activeLibraryId}
        {narrow}
        {imageQuality}
        {focusTitleToken}
        tagOptions={tags.map((t) => t.name)}
        onSaved={handleSaved}
        onTagsChanged={handleTagsChanged}
        onError={showToast}
        onBack={closeMobileEditor}
      />
    {:else}
      <main class="editor-empty">
        <div class="editor-empty-inner">
          <p class="empty-title">{memoLoading ? '読み込み中…' : 'メモを選択してください'}</p>
          {#if !memoLoading}
            <p class="empty-hint">一覧からメモを選ぶか、＋ で新しく作成します。</p>
          {/if}
        </div>
      </main>
    {/if}
  </div>

  {#if settingsOpen}
    <SettingsDialog
      bind:this={settingsRef}
      {appearance}
      {imageQuality}
      configDir={appState.configDir}
      dataDir={appState.dataDir}
      {version}
      canQuit={desktopPlatform}
      update={updates.status}
      updatesSupported={desktopPlatform}
      android={platform === 'android'}
      updateBusy={updates.restarting}
      onChange={changeAppearance}
      onImageQualityChange={(next) => void changeImageQuality(next)}
      onQuit={requestQuit}
      onCheckUpdate={() => void updates.checkManually()}
      onRestartUpdate={() => void updates.restart()}
      onClose={() => (settingsOpen = false)}
    />
  {/if}

  {#if showLibraryDialog}
    <LibraryDialog
      defaultParent={appState.defaultLibraryParent}
      onClose={() => (showLibraryDialog = false)}
      onOpenExisting={dialogOpenExisting}
      onCreate={dialogCreate}
      android={platform === 'android'}
    />
  {/if}

  {#if renameTarget}
    <RenameNotebookDialog
      currentName={renameTarget.name}
      onRename={renameNotebook}
      onClose={() => (renameTarget = null)}
    />
  {/if}

  {#if moveTarget}
    <MoveNotebookDialog
      memoTitle={moveTarget.title}
      currentNotebookId={moveTarget.notebookId}
      notebooks={flatNotebooks}
      busy={moveBusy}
      onMove={moveMemoToNotebook}
      onCancel={closeMoveDialog}
    />
  {/if}

  {#if confirm}
    <ConfirmDialog
      title={confirm.title}
      message={confirm.message}
      details={confirm.details}
      confirmLabel={confirm.confirmLabel}
      busy={confirmBusy}
      onConfirm={runConfirm}
      onCancel={() => {
        if (!confirmBusy) confirm = null;
      }}
    />
  {/if}

  {#if updates.dialogOpen && updates.status}
    <UpdateDialog
      update={updates.status}
      busy={updates.restarting}
      onRestart={updates.restart}
      onRetry={updates.retry}
      onClose={updates.closeDialog}
    />
  {/if}

  {#if pairRequests.length}
    <PairDialog
      client={pairRequests[0].client}
      busy={pairBusy}
      onAllow={() => void answerPair(true)}
      onDeny={() => void answerPair(false)}
    />
  {/if}

  {#if toast.message}
    <div
      class="toast"
      class:has-action={toast.action !== null}
      role="group"
      aria-label="通知"
      onmouseenter={toast.pause}
      onmouseleave={toast.resume}
      onfocusin={toast.pause}
      onfocusout={toast.resume}
    >
      <span role="status">{toast.message}</span>
      {#if toast.action}
        <button
          class="toast-action"
          aria-busy={toast.busy}
          onclick={toast.runAction}
          disabled={toast.busy}
        >
          {toast.busy ? '処理中…' : toast.action.label}
        </button>
      {/if}
    </div>
  {/if}
{/if}

<style>
  .app-shell {
    display: grid;
    grid-template-columns: var(--sidebar-width) var(--list-width) minmax(0, 1fr);
    grid-template-rows: minmax(0, 1fr);
    width: 100%;
    height: 100%;
    overflow: hidden;
  }

  /* 画幅が狭いときは1ペインだけを出す（サイドバー → 一覧 → エディタ）。 */
  .app-shell.narrow {
    grid-template-columns: minmax(0, 1fr);
  }

  .app-shell.narrow :global(.sidebar),
  .app-shell.narrow :global(.list-pane),
  .app-shell.narrow :global(.editor-pane),
  .app-shell.narrow :global(.trash-pane),
  .app-shell.narrow :global(.editor-empty) {
    grid-column: 1;
    grid-row: 1;
    display: none;
    border-right: none;
  }

  @keyframes pane-from-left {
    from {
      opacity: 0.4;
      transform: translateX(-22px);
    }
    to {
      opacity: 1;
      transform: translateX(0);
    }
  }

  @keyframes pane-from-right {
    from {
      opacity: 0.4;
      transform: translateX(22px);
    }
    to {
      opacity: 1;
      transform: translateX(0);
    }
  }

  @keyframes pane-fade {
    from {
      opacity: 0.5;
    }
    to {
      opacity: 1;
    }
  }

  .app-shell.narrow[data-pane='sidebar'] :global(.sidebar) {
    display: flex;
    animation: pane-from-left 0.24s var(--ease-out);
  }

  .app-shell.narrow[data-pane='list'] :global(.list-pane) {
    display: flex;
    animation: pane-fade 0.18s ease-out;
  }

  .app-shell.narrow[data-pane='editor'] :global(.editor-pane),
  .app-shell.narrow[data-pane='editor'] :global(.trash-pane) {
    display: flex;
    animation: pane-from-right 0.24s var(--ease-out);
  }

  .boot {
    display: grid;
    place-items: center;
    height: 100%;
    font-size: 13px;
    color: var(--text-tertiary);
  }

  .boot.error {
    color: var(--accent-ink);
  }

  .editor-empty {
    display: grid;
    place-items: center;
    height: 100%;
    min-width: 0;
    background: var(--bg);
  }

  .editor-empty-inner {
    text-align: center;
    color: var(--text-tertiary);
  }

  .empty-title {
    margin: 0 0 6px;
    font-size: 15px;
    font-weight: 600;
    color: var(--text-secondary);
  }

  .empty-hint {
    margin: 0;
    font-size: 12.5px;
  }

  .toast {
    position: fixed;
    left: 50%;
    bottom: calc(26px + var(--safe-bottom));
    z-index: 100;
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 9px 16px;
    border-radius: 999px;
    background: var(--toast-bg);
    color: var(--toast-text);
    font-size: 12.5px;
    max-width: calc(100vw - 32px);
    box-shadow: var(--shadow-md);
    transform: translateX(-50%);
    animation: toast-in 0.24s var(--ease-out);
  }

  .toast > span {
    min-width: 0;
    overflow-wrap: anywhere;
  }

  .toast.has-action {
    padding: 5px 6px 5px 16px;
  }

  .toast-action {
    flex-shrink: 0;
    height: 32px;
    padding: 0 12px;
    border-radius: 999px;
    background: var(--toast-action-bg);
    color: var(--toast-text);
    font-size: 12.5px;
    font-weight: 600;
    transition: background 0.12s ease, opacity 0.12s ease;
  }

  .toast-action:hover:not(:disabled) {
    background: var(--toast-action-bg-hover);
  }

  .toast-action:disabled {
    opacity: 0.6;
  }

  @keyframes toast-in {
    from {
      opacity: 0;
      transform: translate(-50%, 10px);
    }
    to {
      opacity: 1;
      transform: translate(-50%, 0);
    }
  }
</style>
