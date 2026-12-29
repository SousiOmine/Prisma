<script lang="ts">
  import { onMount } from 'svelte';
  import { ArrowLeft, ChevronRight, Globe, Monitor, Palette, Power, SquarePen, X } from '@lucide/svelte';
  import { AppService } from '../../bindings/github.com/SousiOmine/Prisma';
  import type { WebClipSettings } from '../../bindings/github.com/SousiOmine/Prisma/internal/core/models';
  import type { AutostartStatus, UpdateStatus } from '../../bindings/github.com/SousiOmine/Prisma/models';
  import type { AppearanceValue } from './appearance';
  import { errorMessage } from './format';
  import Modal from './Modal.svelte';
  import SettingsAppearance from './SettingsAppearance.svelte';
  import SettingsDevice, { type AndroidCheckState } from './SettingsDevice.svelte';
  import SettingsEditor from './SettingsEditor.svelte';
  import SettingsStartup from './SettingsStartup.svelte';
  import SettingsWebClip from './SettingsWebClip.svelte';

  interface Props {
    appearance: AppearanceValue;
    imageQuality: 'compress' | 'original';
    configDir: string;
    dataDir: string;
    version: string;
    canQuit: boolean;
    update: UpdateStatus | null;
    updatesSupported: boolean;
    android?: boolean;
    updateBusy: boolean;
    onChange: (next: AppearanceValue) => void;
    onImageQualityChange: (next: 'compress' | 'original') => void;
    onQuit: () => void;
    onCheckUpdate: () => void;
    onRestartUpdate: () => void;
    onClose: () => void;
  }

  let {
    appearance,
    imageQuality,
    configDir,
    dataDir,
    version,
    canQuit,
    update,
    updatesSupported,
    android = false,
    updateBusy,
    onChange,
    onImageQualityChange,
    onQuit,
    onCheckUpdate,
    onRestartUpdate,
    onClose,
  }: Props = $props();

  type CategoryId = 'appearance' | 'editor' | 'webclip' | 'startup' | 'device';

  const categories: { id: CategoryId; label: string; icon: typeof Palette }[] = [
    { id: 'appearance', label: '外観', icon: Palette },
    { id: 'editor', label: 'エディタの動作', icon: SquarePen },
    { id: 'webclip', label: 'ウェブクリップ', icon: Globe },
    { id: 'startup', label: '起動', icon: Power },
    { id: 'device', label: 'この端末', icon: Monitor },
  ];

  let category = $state<CategoryId>('appearance');
  let compact = $state(false);
  let detailOpen = $state(false);
  let panelEl = $state<HTMLElement | null>(null);

  let webClip = $state<WebClipSettings | null>(null);
  let clipError = $state('');
  let clipSaving = $state(false);
  let clipClearing = $state(false);

  let autostart = $state<AutostartStatus | null>(null);
  let autostartBusy = $state(false);
  let autostartError = $state('');

  let androidState = $state<AndroidCheckState>('idle');
  let androidVersion = $state('');
  let androidError = $state('');
  let androidOpening = $state(false);

  const visibleCategories = $derived(categories.filter((c) => c.id !== 'startup' || autostart?.supported === true));
  const activeCategory = $derived(visibleCategories.find((c) => c.id === category) ?? categories[0]);

  const dialogWidth = $derived(compact ? 'min(460px, 100%)' : 'min(720px, 100%)');
  const dialogLayout = $derived(`display:grid;grid-template-columns:${compact ? 'minmax(0, 1fr)' : '190px minmax(0, 1fr)'}`);

  async function checkAndroidUpdate() {
    if (androidState === 'checking') return;
    androidState = 'checking';
    androidVersion = '';
    androidError = '';
    try {
      const res = await AppService.CheckAndroidUpdate();
      if (res?.available) {
        androidVersion = res.version ?? '';
        androidState = 'available';
      } else {
        androidState = 'up-to-date';
      }
    } catch (err) {
      androidError = errorMessage(err);
      androidState = 'error';
    }
  }

  async function openDownloadPage() {
    if (androidOpening) return;
    androidOpening = true;
    try {
      await AppService.OpenDownloadPage();
    } catch (err) {
      androidError = errorMessage(err);
      androidState = 'error';
    } finally {
      androidOpening = false;
    }
  }

  onMount(() => {
    void loadWebClip();
    void loadAutostart();
    const query = window.matchMedia('(max-width: 640px)');
    const sync = () => {
      compact = query.matches;
      if (!compact) detailOpen = false;
    };
    sync();
    query.addEventListener('change', sync);
    return () => query.removeEventListener('change', sync);
  });

  // 狭い画面でカテゴリの中身を開いているときだけ、1段戻る。
  export function back(): boolean {
    if (compact && detailOpen) {
      detailOpen = false;
      return true;
    }
    return false;
  }

  function selectCategory(id: CategoryId) {
    category = id;
    if (compact) detailOpen = true;
    if (panelEl) panelEl.scrollTop = 0;
  }

  async function loadAutostart() {
    try {
      autostart = await AppService.GetAutostart();
    } catch (err) {
      autostartError = errorMessage(err);
    }
  }

  async function toggleAutostart() {
    if (!autostart || autostartBusy || !autostart.supported) return;
    autostartBusy = true;
    autostartError = '';
    try {
      autostart = await AppService.SetAutostart(!autostart.enabled);
    } catch (err) {
      autostartError = errorMessage(err);
    } finally {
      autostartBusy = false;
    }
  }

  async function loadWebClip() {
    try {
      webClip = await AppService.GetWebClipSettings();
    } catch (err) {
      clipError = errorMessage(err);
    }
  }

  async function changeDestination(raw: string) {
    if (!webClip || clipSaving) return;
    const sep = raw.indexOf('\n');
    const libraryID = sep >= 0 ? raw.slice(0, sep) : '';
    const notebookID = sep >= 0 ? raw.slice(sep + 1) : '';
    clipSaving = true;
    clipError = '';
    try {
      webClip = await AppService.SetWebClipDestination(libraryID, notebookID);
    } catch (err) {
      clipError = errorMessage(err);
      // 失敗したら選択欄を保存済みの値へ戻す。
      if (webClip) webClip = { ...webClip };
    } finally {
      clipSaving = false;
    }
  }

  async function clearTokens() {
    if (!webClip || clipClearing) return;
    clipClearing = true;
    clipError = '';
    try {
      webClip = await AppService.ClearWebClipTokens();
    } catch (err) {
      clipError = errorMessage(err);
    } finally {
      clipClearing = false;
    }
  }
</script>

<Modal
  {onClose}
  zIndex={65}
  label="設定"
  width={dialogWidth}
  height="min(520px, 100%)"
  padding="0"
  overflow="hidden"
  dialogStyle={dialogLayout}
  animateOverlay={false}
  narrowPadding
>
  <button class="close" aria-label="閉じる" onclick={onClose}>
    <X size={16} />
  </button>

  <aside class="side" class:compact class:hidden-detail={compact && detailOpen}>
    <h2>設定</h2>
    <nav aria-label="設定のカテゴリ">
      {#each visibleCategories as c (c.id)}
        <button
          class="nav-item"
          class:selected={category === c.id}
          aria-current={category === c.id ? 'page' : undefined}
          onclick={() => selectCategory(c.id)}
        >
          <c.icon size={16} strokeWidth={1.9} aria-hidden="true" />
          <span class="nav-label">{c.label}</span>
          {#if compact}
            <span class="chevron"><ChevronRight size={16} strokeWidth={1.9} aria-hidden="true" /></span>
          {/if}
        </button>
      {/each}
    </nav>
  </aside>

  <section
    class="panel"
    class:compact
    class:hidden-compact={compact && !detailOpen}
    bind:this={panelEl}
    aria-label={activeCategory.label}
  >
    {#key category}
      <div class="panel-inner">
        <div class="panel-head">
          {#if compact}
            <button class="back" aria-label="カテゴリに戻る" onclick={() => (detailOpen = false)}>
              <ArrowLeft size={16} strokeWidth={1.9} />
            </button>
          {/if}
          <h3>{activeCategory.label}</h3>
        </div>

        {#if category === 'appearance'}
          <SettingsAppearance {appearance} {onChange} />
        {:else if category === 'editor'}
          <SettingsEditor value={imageQuality} onChange={onImageQualityChange} />
        {:else if category === 'webclip'}
          <SettingsWebClip
            {webClip}
            {clipError}
            {clipSaving}
            {clipClearing}
            onSelect={(raw) => void changeDestination(raw)}
            onClearTokens={() => void clearTokens()}
          />
        {:else if category === 'startup'}
          <SettingsStartup
            {autostart}
            {autostartBusy}
            {autostartError}
            onToggle={() => void toggleAutostart()}
          />
        {:else}
          <SettingsDevice
            {version}
            {configDir}
            {dataDir}
            {canQuit}
            {update}
            {updatesSupported}
            {android}
            {updateBusy}
            {androidState}
            {androidVersion}
            {androidError}
            {androidOpening}
            {onQuit}
            {onCheckUpdate}
            {onRestartUpdate}
            onCheckAndroidUpdate={() => void checkAndroidUpdate()}
            onOpenDownloadPage={() => void openDownloadPage()}
          />
        {/if}
      </div>
    {/key}
  </section>
</Modal>

<style>
  .close {
    position: absolute;
    top: 12px;
    right: 12px;
    z-index: 2;
    display: grid;
    place-items: center;
    width: 32px;
    height: 32px;
    border-radius: 50%;
    color: var(--text-tertiary);
  }
  .close:hover {
    background: var(--bg-hover);
    color: var(--text);
  }
  .side {
    display: flex;
    flex-direction: column;
    min-height: 0;
    padding: 24px 8px 12px;
    overflow-y: auto;
    background: var(--bg-sidebar);
    border-right: 1px solid var(--border);
  }
  h2 {
    margin: 4px 8px 16px;
    font-size: var(--fs-md);
    font-weight: 700;
    letter-spacing: -0.01em;
  }
  nav {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .nav-item {
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
    padding: 8px 8px;
    border-radius: var(--radius-sm);
    color: var(--text-secondary);
    font-size: var(--fs-sm);
    text-align: left;
    white-space: nowrap;
    transition: background 0.12s ease, color 0.12s ease;
  }
  .nav-item:hover {
    background: var(--bg-hover);
    color: var(--text);
  }
  .nav-item.selected {
    background: var(--bg-active);
    color: var(--accent-ink);
    font-weight: 600;
  }
  .nav-label {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .chevron {
    display: grid;
    place-items: center;
    flex-shrink: 0;
    margin-left: auto;
    opacity: 0.55;
  }
  .panel {
    min-width: 0;
    min-height: 0;
    padding: 24px 24px 24px;
    overflow-y: auto;
    background: var(--bg);
    scroll-behavior: smooth;
  }
  .panel-inner {
    animation: panel-in 0.18s var(--ease-out);
  }
  .panel-head {
    display: flex;
    align-items: center;
    gap: 8px;
    min-height: 32px;
    margin-bottom: 16px;
    padding-right: 32px;
  }
  .panel-head h3 {
    margin: 0;
    font-size: var(--fs-md);
    font-weight: 700;
    letter-spacing: -0.01em;
  }
  .back {
    display: grid;
    place-items: center;
    flex-shrink: 0;
    width: 32px;
    height: 32px;
    margin-left: -8px;
    border-radius: var(--radius-sm);
    color: var(--text-secondary);
  }
  .back:hover {
    background: var(--bg-hover);
    color: var(--text);
  }
  /* 狭い画面ではカテゴリ一覧と内容を1ペインずつで切り替える。 */
  .side.compact {
    padding: 24px 12px 16px;
    border-right: 0;
  }
  .side.compact .nav-item {
    padding: 8px 12px;
    border-radius: var(--radius-md);
    font-size: var(--fs-sm);
  }
  .side.hidden-detail {
    display: none;
  }
  .panel.compact {
    padding: 24px 16px 24px;
  }
  .panel.hidden-compact {
    display: none;
  }
  @keyframes panel-in {
    from {
      opacity: 0;
      transform: translateY(3px);
    }
    to {
      opacity: 1;
      transform: translateY(0);
    }
  }
  @media (pointer: coarse) {
    .close,
    .back {
      width: var(--tap);
      height: var(--tap);
    }
    .nav-item {
      min-height: var(--tap);
    }
  }
</style>
