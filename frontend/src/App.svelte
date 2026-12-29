<script lang="ts">
  import { onMount } from 'svelte';
  import ConfirmDialog from './lib/ConfirmDialog.svelte';
  import EditorPane from './lib/EditorPane.svelte';
  import EmptyPane from './lib/EmptyPane.svelte';
  import LibraryDialog from './lib/LibraryDialog.svelte';
  import MoveNotebookDialog from './lib/MoveNotebookDialog.svelte';
  import NoteList from './lib/NoteList.svelte';
  import PairDialog from './lib/PairDialog.svelte';
  import RenameNotebookDialog from './lib/RenameNotebookDialog.svelte';
  import SettingsDialog from './lib/SettingsDialog.svelte';
  import Sidebar from './lib/Sidebar.svelte';
  import ToastBar from './lib/ToastBar.svelte';
  import TrashList from './lib/TrashList.svelte';
  import TrashPane from './lib/TrashPane.svelte';
  import UpdateDialog from './lib/UpdateDialog.svelte';
  import UpdateNotice from './lib/UpdateNotice.svelte';
  import Welcome from './lib/Welcome.svelte';
  import { flattenNotebooks } from './lib/notebooks';
  import { createToast } from './lib/toast.svelte';
  import type { FlatNotebook } from './lib/types';
  import { createUpdates } from './lib/update.svelte';
  import { createWorkspace } from './lib/workspace.svelte';
  import { WorkspaceState, type EditorHandle } from './lib/workspaceState.svelte';

  const app = new WorkspaceState();
  let editorRef = $state.raw<EditorHandle | null>(null);
  let settingsRef = $state.raw<{ back?: () => boolean } | null>(null);

  const toast = createToast();
  const showToast = toast.show;
  const updates = createUpdates({
    flush: () => editorRef?.flush?.(),
    notify: showToast,
    currentVersion: () => app.version,
  });

  const { view, trash, memo, memoMove, notebooks, library, preferences, pairing, dialogs, shell } = createWorkspace(
    app,
    {
      toast,
      updates,
      flush: () => editorRef?.flush?.(),
      isDirty: () => editorRef?.isDirty?.() ?? false,
      applyExternal: (d) => editorRef?.applyExternal?.(d) ?? false,
      settingsBack: () => settingsRef?.back?.() ?? false,
    },
  );

  const libraries = $derived(app.appState?.libraries ?? []);
  const flatNotebooks = $derived.by((): FlatNotebook[] => flattenNotebooks(app.notebooks));
  const moveTarget = $derived.by(
    () =>
      app.memos.find((m) => m.id === app.moveTargetId) ??
      (app.currentMemo?.id === app.moveTargetId ? app.currentMemo : null),
  );
  const viewHeading = $derived.by(() => {
    if (app.viewKind === 'trash') return 'ごみ箱';
    if (app.searchQuery.trim()) return '検索結果';
    if (app.viewKind === 'notebook')
      return app.notebooks.find((n) => n.id === app.viewNotebookId)?.name ?? 'ノートブック';
    if (app.viewKind === 'unfiled') return '未分類';
    if (app.viewKind === 'tag') return '#' + app.viewTag;
    return 'すべてのメモ';
  });
  const desktopPlatform = $derived(app.platform !== '' && app.platform !== 'android');
  const mobilePane = $derived(
    app.narrow
      ? app.mobileNavOpen
        ? 'sidebar'
        : app.currentMemo || app.currentTrash
          ? 'editor'
          : 'list'
      : '',
  );

  onMount(() => shell.mount());

  $effect(() => {
    preferences.syncTheme();
  });
</script>

{#if app.booting}
  <div class="boot">読み込み中…</div>
{:else if app.bootError}
  <div class="boot error" role="alert">{app.bootError}</div>
{:else if !app.appState || libraries.length === 0}
  <Welcome
    defaultParent={app.appState?.defaultLibraryParent ?? ''}
    onCreate={library.welcomeCreate}
    onOpenExisting={library.welcomeOpenExisting}
    android={app.platform === 'android'}
  />
{:else}
  <div class="app-shell" class:narrow={app.narrow} data-pane={mobilePane}>
    <Sidebar
      appState={app.appState}
      activeLibraryId={app.activeLibraryId}
      notebooks={flatNotebooks}
      viewKind={app.viewKind}
      viewNotebookId={app.viewNotebookId}
      viewTag={app.viewTag}
      tags={app.tags}
      onSelect={view.handleSelectView}
      onOpenAddLibrary={() => (app.showLibraryDialog = true)}
      onRemoveLibrary={library.askRemoveLibrary}
      onCreateNotebook={notebooks.createNotebook}
      onRenameNotebook={notebooks.openRenameNotebook}
      onDeleteNotebook={notebooks.askDeleteNotebook}
      onOpenSettings={() => (app.settingsOpen = true)}
      draggingMemo={app.draggingMemo}
      onDropMemo={memoMove.dropMemoOnNotebook}
      onDropTrash={memoMove.dropMemoOnTrash}
      narrow={app.narrow}
      onCloseNav={() => (app.mobileNavOpen = false)}
    >
      {#snippet footer()}
        {#if updates.notice}
          <UpdateNotice update={updates.notice} onclick={() => updates.openDialog()} />
        {/if}
      {/snippet}
    </Sidebar>
    {#if app.viewKind === 'trash'}
      <TrashList
        entries={app.trashEntries}
        selectedName={app.selectedTrashName}
        loading={app.trashLoading}
        onSelect={trash.selectTrash}
        onRestore={trash.restoreTrash}
        onDelete={trash.askDeleteTrashEntry}
        onEmpty={trash.askEmptyTrash}
        narrow={app.narrow}
        onMenu={() => (app.mobileNavOpen = true)}
      />
    {:else}
      <NoteList
        memos={app.memos}
        selectedId={app.selectedMemoId}
        heading={viewHeading}
        query={app.searchQuery}
        loading={app.listLoading}
        onSelect={memo.selectMemo}
        onNew={memo.newMemo}
        onQuery={view.handleQuery}
        onDuplicate={memo.duplicateMemo}
        onMove={memoMove.openMoveDialog}
        onTrash={memo.handleTrash}
        draggingId={app.draggingMemo?.id ?? ''}
        onDragStart={memoMove.beginMemoDrag}
        onDragEnd={memoMove.endMemoDrag}
        narrow={app.narrow}
        onMenu={() => (app.mobileNavOpen = true)}
      />
    {/if}
    {#if app.viewKind === 'trash'}
      {#if app.currentTrash}
        {#key app.currentTrash.name}
          <TrashPane
            entry={app.currentTrash}
            narrow={app.narrow}
            busy={app.trashBusy}
            onRestore={trash.restoreCurrentTrash}
            onDelete={trash.deleteCurrentTrash}
            onBack={trash.closeMobileTrash}
          />
        {/key}
      {:else}
        <EmptyPane title="ごみ箱のメモを選択してください" hint="元に戻すか、完全に削除できます。" />
      {/if}
    {:else if app.currentMemo}
      <EditorPane
        bind:this={editorRef}
        memo={app.currentMemo}
        libraryId={app.activeLibraryId}
        narrow={app.narrow}
        imageQuality={app.imageQuality}
        focusTitleToken={app.focusTitleToken}
        tagOptions={app.tags.map((t) => t.name)}
        onSaved={memo.handleSaved}
        onTagsChanged={memo.handleTagsChanged}
        onError={showToast}
        onBack={memo.closeMobileEditor}
      />
    {:else}
      <EmptyPane
        title={app.memoLoading ? '読み込み中…' : 'メモを選択してください'}
        hint={app.memoLoading ? undefined : '一覧からメモを選ぶか、＋ で新しく作成します。'}
      />
    {/if}
  </div>

  {#if app.settingsOpen}
    <SettingsDialog
      bind:this={settingsRef}
      appearance={app.appearance}
      imageQuality={app.imageQuality}
      configDir={app.appState.configDir}
      dataDir={app.appState.dataDir}
      version={app.version}
      canQuit={desktopPlatform}
      update={updates.status}
      updatesSupported={desktopPlatform}
      android={app.platform === 'android'}
      updateBusy={updates.restarting}
      onChange={preferences.changeAppearance}
      onImageQualityChange={(next) => void preferences.changeImageQuality(next)}
      onQuit={shell.requestQuit}
      onCheckUpdate={() => void updates.checkManually()}
      onRestartUpdate={() => void updates.restart()}
      onClose={() => (app.settingsOpen = false)}
    />
  {/if}

  {#if app.showLibraryDialog}
    <LibraryDialog
      defaultParent={app.appState.defaultLibraryParent}
      onClose={() => (app.showLibraryDialog = false)}
      onOpenExisting={library.dialogOpenExisting}
      onCreate={library.dialogCreate}
      android={app.platform === 'android'}
    />
  {/if}

  {#if app.renameTarget}
    <RenameNotebookDialog
      currentName={app.renameTarget.name}
      onRename={notebooks.renameNotebook}
      onClose={() => (app.renameTarget = null)}
    />
  {/if}

  {#if moveTarget}
    <MoveNotebookDialog
      memoTitle={moveTarget.title}
      currentNotebookId={moveTarget.notebookId}
      notebooks={flatNotebooks}
      busy={app.moveBusy}
      onMove={memoMove.moveMemoToNotebook}
      onCancel={memoMove.closeMoveDialog}
    />
  {/if}

  {#if app.confirm}
    <ConfirmDialog
      title={app.confirm.title}
      message={app.confirm.message}
      details={app.confirm.details}
      confirmLabel={app.confirm.confirmLabel}
      busy={app.confirmBusy}
      onConfirm={dialogs.runConfirm}
      onCancel={dialogs.cancelConfirm}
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

  {#if app.pairRequests.length}
    <PairDialog
      client={app.pairRequests[0].client}
      busy={app.pairBusy}
      onAllow={() => void pairing.answerPair(true)}
      onDeny={() => void pairing.answerPair(false)}
    />
  {/if}

  <ToastBar {toast} />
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
    font-size: var(--fs-xs);
    color: var(--text-tertiary);
  }

  .boot.error {
    color: var(--danger-ink);
  }
</style>
