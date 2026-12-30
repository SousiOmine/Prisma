<script lang="ts">
  import { onMount } from 'svelte';
  import { ArrowLeft, ChevronRight, Globe, Monitor, Palette, Power, SquarePen, X } from '@lucide/svelte';
  import type { UpdateStatus } from '../../bindings/github.com/SousiOmine/Prisma/models';
  import type { AppearanceValue } from './appearance';
  import Modal from './Modal.svelte';
  import SettingsAppearance from './SettingsAppearance.svelte';
  import SettingsDevice from './SettingsDevice.svelte';
  import SettingsEditor from './SettingsEditor.svelte';
  import SettingsStartup from './SettingsStartup.svelte';
  import SettingsWebClip from './SettingsWebClip.svelte';
  import { createSettingsState } from './settingsState.svelte';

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
  let fullscreen = $state(false);
  let detailOpen = $state(false);
  let panelEl = $state<HTMLElement | null>(null);

  const data = createSettingsState();

  const visibleCategories = $derived(categories.filter((c) => c.id !== 'startup' || data.autostart.status?.supported === true));
  const activeCategory = $derived(visibleCategories.find((c) => c.id === category) ?? categories[0]);

  const dialogWidth = $derived(compact ? 'min(460px, 100%)' : 'min(720px, 100%)');
  const dialogLayout = $derived(`display:grid;grid-template-columns:${compact ? 'minmax(0, 1fr)' : '190px minmax(0, 1fr)'}`);

  onMount(() => {
    data.load();
    const query = window.matchMedia('(max-width: 640px)');
    const sync = () => {
      compact = query.matches;
      if (!compact) detailOpen = false;
    };
    sync();
    query.addEventListener('change', sync);
    // タッチ端末では設定を全画面で開く。
    const fsQuery = window.matchMedia('(pointer: coarse)');
    const syncFullscreen = () => {
      fullscreen = fsQuery.matches;
    };
    syncFullscreen();
    fsQuery.addEventListener('change', syncFullscreen);
    return () => {
      query.removeEventListener('change', sync);
      fsQuery.removeEventListener('change', syncFullscreen);
    };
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
</script>

<Modal
  {onClose}
  zIndex={65}
  label="設定"
  width={fullscreen ? undefined : dialogWidth}
  height={fullscreen ? undefined : 'min(520px, 100%)'}
  padding="0"
  overflow="hidden"
  dialogStyle={dialogLayout}
  animateOverlay={false}
  narrowPadding
  {fullscreen}
>
  <button class="close" class:fullscreen aria-label="閉じる" onclick={onClose}>
    <X size={16} />
  </button>

  <aside class="side" class:compact class:fullscreen class:hidden-detail={compact && detailOpen}>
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
    class:fullscreen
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
            webClip={data.clip.state.webClip}
            clipError={data.clip.state.error}
            clipSaving={data.clip.state.saving}
            clipClearing={data.clip.state.clearing}
            onSelect={(raw) => void data.clip.changeDestination(raw)}
            onClearTokens={() => void data.clip.clearTokens()}
          />
        {:else if category === 'startup'}
          <SettingsStartup
            autostart={data.autostart.status}
            autostartBusy={data.autostart.busy}
            autostartError={data.autostart.error}
            onToggle={() => void data.autostart.toggle()}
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
            androidState={data.android.state}
            androidVersion={data.android.version}
            androidError={data.android.error}
            androidOpening={data.android.opening}
            {onQuit}
            {onCheckUpdate}
            {onRestartUpdate}
            onCheckAndroidUpdate={() => void data.android.check()}
            onOpenDownloadPage={() => void data.android.openPage()}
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
  /* 全画面では画面端のシステムバーぶんの余白を中の画面で確保する。 */
  .close.fullscreen {
    top: calc(12px + var(--safe-top));
    right: calc(12px + var(--safe-right));
  }
  .side.fullscreen {
    padding-top: calc(24px + var(--safe-top));
    padding-bottom: calc(16px + var(--safe-bottom));
    padding-left: calc(12px + var(--safe-left));
  }
  .panel.fullscreen {
    padding-top: calc(24px + var(--safe-top));
    padding-right: calc(16px + var(--safe-right));
    padding-bottom: calc(24px + var(--safe-bottom));
    padding-left: calc(16px + var(--safe-left));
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
    .nav-item,
    .side.compact .nav-item {
      min-height: var(--tap);
      font-size: var(--fs-md);
    }
  }
</style>
