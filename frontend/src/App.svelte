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
    TrashDetail,
    TrashEntry,
  } from '../bindings/github.com/SousiOmine/Prisma/internal/core/models';
  import type { UpdateStatus } from '../bindings/github.com/SousiOmine/Prisma/models';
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
  import { applyAppearance, applySafeArea, resolvedDark, watchSystemTheme } from './lib/appearance';
  import { errorMessage } from './lib/format';
  import { summaryOf, type FlatNotebook, type ViewKind } from './lib/types';

  let appState = $state<State | null>(null);
  let booting = $state(true);
  let bootError = $state('');

  let activeLibraryId = $state('');
  let viewKind = $state<ViewKind>('all');
  let viewNotebookId = $state('');
  let notebooks = $state<NotebookInfo[]>([]);
  let memos = $state<MemoSummary[]>([]);
  let listLoading = $state(false);
  let selectedMemoId = $state('');
  let currentMemo = $state<MemoDetail | null>(null);
  let memoLoading = $state(false);
  let searchQuery = $state('');
  let moveTargetId = $state('');
  let moveBusy = $state(false);
  let trashEntries = $state<TrashEntry[]>([]);
  let trashLoading = $state(false);
  let trashBusy = $state(false);
  let selectedTrashName = $state('');
  let currentTrash = $state<TrashDetail | null>(null);
  let trashListSeq = 0;
  let trashOpenSeq = 0;
  let renameTarget = $state<FlatNotebook | null>(null);
  let renameBusy = $state(false);

  let appearance = $state<Appearance>({ theme: 'system', accent: '#d64050' });
  let settingsOpen = $state(false);
  let version = $state('');
  let narrow = $state(false);
  let mobileNavOpen = $state(false);

  let showLibraryDialog = $state(false);
  let confirm = $state<{
    title: string;
    message: string;
    confirmLabel: string;
    action: () => Promise<void>;
  } | null>(null);
  let confirmBusy = $state(false);
  let toast = $state('');
  let toastAction = $state.raw<{ label: string; run: () => Promise<void> | void } | null>(null);
  let toastBusy = $state(false);
  let toastTimer: ReturnType<typeof setTimeout> | undefined;

  let update = $state<UpdateStatus | null>(null);
  let updateDialogOpen = $state(false);
  let updateRestarting = $state(false);
  let updateUnsubscribe: (() => void) | undefined;

  let shareUnsubscribe: (() => void) | undefined;
  let sharedBusy = $state(false);
  let pendingShare = $state<{ text: string; subject?: string } | null>(null);

  let platform = $state('');
  let pairRequests = $state<{ id: string; client: string }[]>([]);
  let pairBusy = $state(false);
  let pairUnsubscribe: (() => void) | undefined;
  let quitUnsubscribe: (() => void) | undefined;
  let libraryChangeUnsubscribe: (() => void) | undefined;

  let focusTitleToken = $state(0);
  let editorRef = $state.raw<{
    flush?: () => Promise<void>;
    isDirty?: () => boolean;
    applyExternal?: (m: MemoDetail) => boolean;
  } | null>(null);
  let settingsRef = $state.raw<{ back?: () => boolean } | null>(null);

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
    return 'すべてのメモ';
  });
  const noticeUpdate = $derived(update && hasUpdate(update) ? update : null);
  const desktopPlatform = $derived(platform !== '' && platform !== 'android');
  const mobilePane = $derived(narrow ? (mobileNavOpen ? 'sidebar' : currentMemo || currentTrash ? 'editor' : 'list') : '');

  function flattenNotebooks(list: NotebookInfo[]): FlatNotebook[] {
    const byParent = new Map<string, NotebookInfo[]>();
    for (const n of list) {
      const key = n.parentId ?? '';
      const arr = byParent.get(key);
      if (arr) arr.push(n);
      else byParent.set(key, [n]);
    }
    const cmp = (a: NotebookInfo, b: NotebookInfo) =>
      a.sort - b.sort || a.name.localeCompare(b.name, 'ja');
    const out: FlatNotebook[] = [];
    const walk = (parent: string, depth: number) => {
      const kids = (byParent.get(parent) ?? []).sort(cmp);
      for (const k of kids) {
        out.push({ ...k, depth });
        walk(k.id, depth + 1);
      }
    };
    walk('', 0);
    return out;
  }

  onMount(() => {
    void boot();
    void initUpdates();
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
    window.addEventListener('keydown', onGlobalKey);
    window.addEventListener('focus', onWindowFocus);
    window.addEventListener('resize', refreshSafeArea);
    window.__prismaAndroidBack = androidBack;
    return () => {
      delete window.__prismaAndroidBack;
      updateUnsubscribe?.();
      shareUnsubscribe?.();
      pairUnsubscribe?.();
      quitUnsubscribe?.();
      libraryChangeUnsubscribe?.();
      mq.removeEventListener('change', syncNarrow);
      unwatchTheme();
      window.removeEventListener('keydown', onGlobalKey);
      window.removeEventListener('focus', onWindowFocus);
      window.removeEventListener('resize', refreshSafeArea);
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
    if (updateDialogOpen) {
      if (!updateRestarting) updateDialogOpen = false;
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

  function onGlobalKey(e: KeyboardEvent) {
    const mod = e.metaKey || e.ctrlKey;
    if (mod && !e.shiftKey && !e.altKey && e.key.toLowerCase() === 'n') {
      e.preventDefault();
      if (appState && !showLibraryDialog && !settingsOpen && !confirm && !renameTarget) void newMemo();
    }
  }

  const UPDATE_EVENT = 'prisma:update';
  const updateVisibleStates = new Set(['available', 'downloading', 'verifying', 'installing', 'ready', 'error']);
  const updateWorkingStates = new Set(['checking', 'available', 'downloading', 'verifying', 'installing']);

  function hasUpdate(s: UpdateStatus | null): boolean {
    return !!s && !!s.version && updateVisibleStates.has(s.state);
  }

  async function initUpdates() {
    updateUnsubscribe = Events.On(UPDATE_EVENT, (event) => {
      const next = event.data as UpdateStatus | null;
      if (next && typeof next === 'object') update = next;
    });
    try {
      update = await AppService.GetUpdateStatus();
    } catch {
      return;
    }
    // 起動直後は書き始めを妨げないよう、少し待ってから確認する。
    setTimeout(() => {
      void AppService.CheckForUpdates().catch(() => {});
    }, 2500);
  }

  async function restartToUpdate() {
    if (!update || update.state !== 'ready' || updateRestarting) return;
    updateRestarting = true;
    try {
      await editorRef?.flush?.();
      await AppService.RestartToUpdate();
    } catch (err) {
      updateRestarting = false;
      showToast(errorMessage(err));
    }
  }

  // 設定画面や「再試行」から呼ぶ、利用者が頼んだ更新確認。結果は update に
  // 反映され、確認そのものに失敗したときは error として画面に出る。
  async function checkUpdatesManually() {
    if (update && (updateWorkingStates.has(update.state) || update.state === 'ready')) return;
    const base: UpdateStatus = update ?? { currentVersion: version, state: 'idle', progress: 0 };
    update = { ...base, state: 'checking', version: '', notes: '', publishedAt: '', size: 0, progress: 0, error: '' };
    try {
      await AppService.CheckForUpdatesManually();
    } catch (err) {
      update = { ...(update ?? base), state: 'error', error: errorMessage(err) };
    }
  }

  function retryUpdate() {
    void checkUpdatesManually();
  }

  function closeUpdateDialog() {
    if (!updateRestarting) updateDialogOpen = false;
  }

  async function boot() {
    try {
      appState = await AppService.GetState();
      if (appState.appearance) appearance = appState.appearance;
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

  async function activateLibrary(id: string) {
    activeLibraryId = id;
    localStorage.setItem('prisma.lastLibrary', id);
    viewKind = 'all';
    viewNotebookId = '';
    searchQuery = '';
    selectedMemoId = '';
    currentMemo = null;
    notebooks = [];
    memos = [];
    trashEntries = [];
    selectedTrashName = '';
    currentTrash = null;
    memoSeq++;
    trashListSeq++;
    trashOpenSeq++;
    renameTarget = null;
    renameBusy = false;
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
    await Promise.all([loadNotebooks(), loadCurrentView()]);
    await reloadCurrentMemoIfChanged();
  }

  // フォルダが外部で変わったときの反映。一覧とノートブックを取り直し、
  // 開いているメモは未編集のときだけ読み直す。
  async function reloadFromExternalChange() {
    const lib = activeLibraryId;
    if (!lib) return;
    await Promise.all([loadNotebooks(), loadCurrentView()]);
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
    const seq = memoSeq;
    let d: MemoDetail | null;
    try {
      d = await AppService.GetMemo(lib, id);
    } catch (err) {
      if (seq !== memoSeq || selectedMemoId !== id || lib !== activeLibraryId) return;
      if (editorRef?.isDirty?.()) return;
      memoSeq++;
      selectedMemoId = '';
      currentMemo = null;
      showToast('開いていたメモが見つからなくなりました');
      return;
    }
    if (!d || seq !== memoSeq || selectedMemoId !== id || lib !== activeLibraryId) return;
    const cur = currentMemo;
    if (!cur || cur.id !== d.id) return;
    if (cur.updatedAt === d.updatedAt && cur.title === d.title && cur.bodyHtml === d.bodyHtml) return;
    if (editorRef?.applyExternal?.(d)) {
      currentMemo = d;
    } else if (editorRef?.isDirty?.()) {
      showToast('別のウィンドウでこのメモが更新されました');
    }
  }

  let listSeq = 0;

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

  async function loadMemos() {
    const lib = activeLibraryId;
    if (!lib) {
      memos = [];
      return;
    }
    const seq = ++listSeq;
    listLoading = true;
    try {
      const q = searchQuery.trim();
      let res: MemoSummary[];
      if (q) {
        res = (await AppService.Search(lib, q, 100)) ?? [];
      } else {
        const filter =
          viewKind === 'notebook'
            ? { notebookId: viewNotebookId, unfiled: false, includeSub: true }
            : viewKind === 'unfiled'
              ? { notebookId: '', unfiled: true, includeSub: false }
              : { notebookId: '', unfiled: false, includeSub: false };
        res = (await AppService.ListMemos(lib, filter)) ?? [];
      }
      if (seq === listSeq) memos = res;
    } catch (err) {
      if (seq === listSeq) showToast(errorMessage(err));
    } finally {
      if (seq === listSeq) listLoading = false;
    }
  }

  async function loadTrash() {
    const lib = activeLibraryId;
    if (!lib) {
      trashEntries = [];
      return;
    }
    const seq = ++trashListSeq;
    trashLoading = true;
    try {
      const res = (await AppService.ListTrash(lib)) ?? [];
      if (seq !== trashListSeq) return;
      trashEntries = res;
      if (selectedTrashName && !res.some((e) => e.name === selectedTrashName)) {
        closeMobileTrash();
      }
    } catch (err) {
      if (seq === trashListSeq) showToast(errorMessage(err));
    } finally {
      if (seq === trashListSeq) trashLoading = false;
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
    const seq = ++trashOpenSeq;
    selectedTrashName = name;
    try {
      const d = await AppService.GetTrash(lib, name);
      if (seq !== trashOpenSeq || selectedTrashName !== name) return;
      currentTrash = d;
    } catch (err) {
      if (seq !== trashOpenSeq || selectedTrashName !== name) return;
      selectedTrashName = '';
      currentTrash = null;
      showToast(errorMessage(err));
    }
  }

  function closeMobileTrash() {
    trashOpenSeq++;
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
      void loadNotebooks();
      await loadTrash();
    } catch (err) {
      if (lib === activeLibraryId) {
        showToast(errorMessage(err));
        void loadNotebooks();
        await loadTrash();
      }
    } finally {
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
        trashOpenSeq++;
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

  async function handleSelectView(libraryId: string, kind: ViewKind, notebookId = '') {
    await editorRef?.flush?.();
    mobileNavOpen = false;
    if (libraryId !== activeLibraryId) {
      activeLibraryId = libraryId;
      localStorage.setItem('prisma.lastLibrary', libraryId);
      clearToast();
      searchQuery = '';
      selectedMemoId = '';
      currentMemo = null;
      notebooks = [];
      trashEntries = [];
      selectedTrashName = '';
      currentTrash = null;
      renameTarget = null;
      renameBusy = false;
      viewKind = kind;
      viewNotebookId = notebookId;
      memoSeq++;
      trashListSeq++;
      trashOpenSeq++;
      await refreshLibrary();
      return;
    }
    const nextTrash = kind === 'trash';
    if (nextTrash) {
      memoSeq++;
      selectedMemoId = '';
      currentMemo = null;
      memoLoading = false;
      if (viewKind !== 'trash') closeMobileTrash();
    } else if (viewKind === 'trash') {
      closeMobileTrash();
    }
    viewKind = kind;
    viewNotebookId = notebookId;
    searchQuery = '';
    if (nextTrash) {
      await loadTrash();
    } else {
      await loadMemos();
    }
  }

  let memoSeq = 0;

  async function selectMemo(id: string) {
    if (id === selectedMemoId) return;
    const seq = ++memoSeq;
    await editorRef?.flush?.();
    if (seq !== memoSeq) return;
    selectedMemoId = id;
    memoLoading = true;
    try {
      const d = await AppService.GetMemo(activeLibraryId, id);
      if (seq === memoSeq && d) currentMemo = d;
    } catch (err) {
      showToast(errorMessage(err));
    } finally {
      if (seq === memoSeq) memoLoading = false;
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
        searchQuery = '';
        closeMobileTrash();
      }
      if (searchQuery.trim()) searchQuery = '';
      await loadMemos();
      selectedMemoId = d.id;
      currentMemo = d;
      memoSeq++;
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
      const d = await AppService.CreateMemo(lib, notebookId);
      if (!d) return;
      if (searchQuery.trim()) {
        searchQuery = '';
        await loadMemos();
      }
      memos = [summaryOf(d), ...memos.filter((m) => m.id !== d.id)];
      selectedMemoId = d.id;
      currentMemo = d;
      memoSeq++;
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
      memoSeq++;
      memoLoading = false;
      showToast('メモのコピーを作成しました');
      void loadNotebooks();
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

  async function moveMemoToNotebook(targetNotebookId: string) {
    const lib = activeLibraryId;
    const id = moveTargetId;
    if (!lib || !id || moveBusy) return;
    moveBusy = true;
    try {
      await editorRef?.flush?.();
      const d = await AppService.MoveMemo(lib, id, targetNotebookId);
      if (!d) return;
      if (currentMemo?.id === id) currentMemo = d;
      moveTargetId = '';
      showToast('メモを移動しました');
      await Promise.all([loadMemos(), loadNotebooks()]);
    } catch (err) {
      showToast(errorMessage(err));
    } finally {
      moveBusy = false;
    }
  }

  let appearanceSeq = 0;

  async function changeAppearance(next: Appearance) {
    const seq = ++appearanceSeq;
    const prev = appearance;
    appearance = next;
    try {
      const saved = await AppService.SetAppearance(next.theme, next.accent);
      if (seq === appearanceSeq && saved) appearance = saved;
    } catch (err) {
      if (seq === appearanceSeq) appearance = prev;
      showToast(errorMessage(err));
    }
  }

  async function closeMobileEditor() {
    await editorRef?.flush?.();
    memoSeq++;
    selectedMemoId = '';
    currentMemo = null;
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

  async function handleTrash(id: string) {
    memoSeq++;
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
      await Promise.all([loadNotebooks(), loadCurrentView()]);
    } catch (err) {
      if (lib === activeLibraryId) {
        showToast(errorMessage(err));
        void loadNotebooks();
        await loadCurrentView();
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
        memoSeq++;
        selectedMemoId = '';
        currentMemo = null;
        memoLoading = false;
      }
      showToast('ノートブックの名前を変更しました');
    } finally {
      renameBusy = false;
    }
  }

  function notebookSubtreeIds(rootId: string): Set<string> {
    const ids = new Set<string>([rootId]);
    let changed = true;
    while (changed) {
      changed = false;
      for (const n of notebooks) {
        if (!ids.has(n.id) && ids.has(n.parentId ?? '')) {
          ids.add(n.id);
          changed = true;
        }
      }
    }
    return ids;
  }

  async function deleteNotebook(nb: FlatNotebook) {
    const lib = activeLibraryId;
    if (!lib) return;
    const affected = notebookSubtreeIds(nb.id);
    try {
      await editorRef?.flush?.();
      const count = await AppService.DeleteNotebook(lib, nb.id);
      if (lib !== activeLibraryId) return;
      if (viewKind === 'notebook' && affected.has(viewNotebookId)) {
        viewKind = 'all';
        viewNotebookId = '';
        searchQuery = '';
      }
      if (currentMemo && affected.has(currentMemo.notebookId)) {
        memoSeq++;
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
        if (viewKind === 'notebook' && !notebooks.some((n) => n.id === viewNotebookId)) {
          viewKind = 'all';
          viewNotebookId = '';
          searchQuery = '';
        }
        const openMemo = currentMemo;
        if (openMemo && openMemo.notebookId && !notebooks.some((n) => n.id === openMemo.notebookId)) {
          memoSeq++;
          selectedMemoId = '';
          currentMemo = null;
          memoLoading = false;
        }
        if (viewKind === 'trash') await loadTrash();
        else await loadMemos();
      }
    }
  }

  function askDeleteNotebook(nb: FlatNotebook) {
    confirm = {
      title: 'ノートブックを削除',
      message: `「${nb.name}」とサブノートブックを削除します。中のメモはゴミ箱に移動します。`,
      confirmLabel: '削除',
      action: async () => {
        await deleteNotebook(nb);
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
            selectedMemoId = '';
            currentMemo = null;
            notebooks = [];
            memos = [];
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

  // Android は Wails のフォルダ選択ダイアログを使えないため、端末のフォルダ選択
  // 画面を開き、選ばれたフォルダのパスを "prisma:library-folder" イベントで受け取る。
  function pickAndroidFolder(): Promise<string | null> {
    return new Promise((resolve, reject) => {
      const wails = (window as unknown as { wails?: { pickLibraryFolder?: () => void } }).wails;
      if (!wails || typeof wails.pickLibraryFolder !== 'function') {
        reject(new Error('この端末ではフォルダを選べません'));
        return;
      }
      let done = false;
      let off: (() => void) | undefined;
      off = Events.On('prisma:library-folder', (event) => {
        if (done) return;
        done = true;
        off?.();
        const data = event.data as { path?: unknown; cancelled?: unknown; error?: unknown } | null;
        if (data && typeof data.path === 'string' && data.path) {
          resolve(data.path);
        } else if (data && data.cancelled) {
          resolve(null);
        } else {
          const message = data && typeof data.error === 'string' ? data.error : '';
          reject(new Error(message || 'フォルダを選べませんでした'));
        }
      });
      try {
        wails.pickLibraryFolder();
      } catch (err) {
        done = true;
        off?.();
        reject(err instanceof Error ? err : new Error(String(err)));
      }
    });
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
  function onWindowFocus() {
    if (booting || !activeLibraryId) return;
    const now = Date.now();
    if (now - lastFocusRefresh < 1200) return;
    lastFocusRefresh = now;
    setTimeout(() => {
      void (async () => {
        // 先に保存すると外部の変更を上書きするので、読み直してから判断する。
        if (activeLibraryId) await refreshLibrary();
      })();
    }, 150);
  }

  let toastDeadline = 0;
  let toastPaused = false;

  function hideToast() {
    toast = '';
    toastAction = null;
    toastBusy = false;
    toastPaused = false;
  }

  function scheduleToastTimer(ms: number) {
    clearTimeout(toastTimer);
    toastDeadline = Date.now() + ms;
    toastTimer = setTimeout(hideToast, ms);
  }

  function pauseToastTimer() {
    if (!toast || toastPaused || toastBusy) return;
    toastPaused = true;
    clearTimeout(toastTimer);
    toastDeadline = Math.max(0, toastDeadline - Date.now());
  }

  function resumeToastTimer() {
    if (!toast || !toastPaused || toastBusy) return;
    toastPaused = false;
    scheduleToastTimer(Math.max(1500, toastDeadline));
  }

  function clearToast() {
    clearTimeout(toastTimer);
    hideToast();
  }

  function showToast(msg: string, action?: { label: string; run: () => Promise<void> | void }) {
    clearTimeout(toastTimer);
    toast = msg;
    toastAction = action ?? null;
    toastBusy = false;
    toastPaused = false;
    scheduleToastTimer(action ? 6000 : 3600);
  }

  async function runToastAction() {
    const action = toastAction;
    if (!action || toastBusy) return;
    toastBusy = true;
    toastPaused = false;
    clearTimeout(toastTimer);
    try {
      await action.run();
    } finally {
      if (toastAction === action) {
        toastBusy = false;
        scheduleToastTimer(3600);
      }
    }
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
      pairRequests = pairRequests.slice(1);
    } catch (err) {
      pairRequests = pairRequests.slice(1);
      showToast(errorMessage(err));
    } finally {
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
      onSelect={handleSelectView}
      onOpenAddLibrary={() => (showLibraryDialog = true)}
      onRemoveLibrary={askRemoveLibrary}
      onCreateNotebook={createNotebook}
      onRenameNotebook={openRenameNotebook}
      onDeleteNotebook={askDeleteNotebook}
      onOpenSettings={() => (settingsOpen = true)}
      {narrow}
      onCloseNav={() => (mobileNavOpen = false)}
    >
      {#snippet footer()}
        {#if noticeUpdate}
          <UpdateNotice update={noticeUpdate} onclick={() => (updateDialogOpen = true)} />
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
        {focusTitleToken}
        onSaved={handleSaved}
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
      configDir={appState.configDir}
      dataDir={appState.dataDir}
      {version}
      canQuit={desktopPlatform}
      {update}
      updatesSupported={desktopPlatform}
      android={platform === 'android'}
      updateBusy={updateRestarting}
      onChange={changeAppearance}
      onQuit={requestQuit}
      onCheckUpdate={() => void checkUpdatesManually()}
      onRestartUpdate={() => void restartToUpdate()}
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
      confirmLabel={confirm.confirmLabel}
      busy={confirmBusy}
      onConfirm={runConfirm}
      onCancel={() => {
        if (!confirmBusy) confirm = null;
      }}
    />
  {/if}

  {#if updateDialogOpen && update}
    <UpdateDialog
      {update}
      busy={updateRestarting}
      onRestart={restartToUpdate}
      onRetry={retryUpdate}
      onClose={closeUpdateDialog}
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

  {#if toast}
    <div
      class="toast"
      class:has-action={toastAction !== null}
      role="group"
      aria-label="通知"
      onmouseenter={pauseToastTimer}
      onmouseleave={resumeToastTimer}
      onfocusin={pauseToastTimer}
      onfocusout={resumeToastTimer}
    >
      <span role="status">{toast}</span>
      {#if toastAction}
        <button
          class="toast-action"
          aria-busy={toastBusy}
          onclick={runToastAction}
          disabled={toastBusy}
        >
          {toastBusy ? '処理中…' : toastAction.label}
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
