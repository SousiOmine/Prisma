<script lang="ts">
  import { Gem } from '@lucide/svelte';
  import { errorMessage } from './format';

  interface Props {
    defaultParent: string;
    onCreate: (name: string) => Promise<void>;
    onOpenExisting: () => Promise<void>;
    android?: boolean;
  }

  let { defaultParent, onCreate, onOpenExisting, android = false }: Props = $props();

  let name = $state('デフォルトライブラリ');
  let busy = $state(false);
  let error = $state('');

  async function create(e: SubmitEvent) {
    e.preventDefault();
    const n = name.trim();
    if (!n || busy) return;
    busy = true;
    error = '';
    try {
      await onCreate(n);
    } catch (err) {
      error = errorMessage(err);
    } finally {
      busy = false;
    }
  }

  async function openExisting() {
    if (busy) return;
    busy = true;
    error = '';
    try {
      await onOpenExisting();
    } catch (err) {
      error = errorMessage(err);
    } finally {
      busy = false;
    }
  }
</script>

<div class="welcome">
  <div class="welcome-inner">
    <div class="mark" aria-hidden="true"><Gem size={26} strokeWidth={2} /></div>
    <h1>Prisma</h1>
    <p class="lead">思いついたことを、すぐに書き留める。</p>

    <form class="start-form" onsubmit={create}>
      <label class="field-label" for="library-name">はじめてのライブラリ</label>
      <div class="row">
        <input id="library-name" bind:value={name} placeholder="デフォルトライブラリ" disabled={busy} autocomplete="off" />
        <button class="primary" type="submit" disabled={busy || !name.trim()}>
          {busy ? '準備中…' : '作成'}
        </button>
      </div>
      <p class="hint" title={`${defaultParent}/${name.trim() || '…'}`}>
        作成先: {defaultParent}/{name.trim() || '…'}
      </p>
    </form>

    <div class="divider"><span>または</span></div>

    <button class="secondary" onclick={openExisting} disabled={busy}>既存のフォルダを開く</button>

    {#if android}
      <p class="android-note">フォルダを選ぶため、最初に「すべてのファイルへのアクセス」を許可します。</p>
    {/if}

    {#if error}
      <p class="error" role="alert">{error}</p>
    {/if}
  </div>
</div>

<style>
  .welcome {
    display: grid;
    place-items: center;
    height: 100%;
    padding: 24px;
    background: var(--bg);
  }

  .welcome-inner {
    width: min(420px, 100%);
    text-align: center;
  }

  .mark {
    display: inline-grid;
    place-items: center;
    width: 56px;
    height: 56px;
    margin-bottom: 14px;
    border-radius: 16px;
    background: var(--accent-soft);
    color: var(--accent);
  }

  h1 {
    margin: 0;
    font-size: 30px;
    font-weight: 700;
    letter-spacing: -0.02em;
  }

  .lead {
    margin: 6px 0 30px;
    font-size: 14px;
    color: var(--text-secondary);
  }

  .field-label {
    display: block;
    margin-bottom: 6px;
    text-align: left;
    font-size: 12px;
    font-weight: 600;
    color: var(--text-secondary);
  }

  .row {
    display: flex;
    gap: 8px;
  }

  input {
    flex: 1;
    min-width: 0;
    height: 40px;
    padding: 0 12px;
    border: 1px solid var(--border-strong);
    border-radius: 10px;
    background: var(--bg);
    font-size: 14px;
    outline: none;
  }

  input:focus {
    border-color: var(--accent);
    box-shadow: 0 0 0 3px var(--accent-soft);
  }

  .primary {
    height: 40px;
    padding: 0 20px;
    border-radius: 10px;
    background: var(--accent);
    color: var(--on-accent);
    font-size: 14px;
    font-weight: 600;
    white-space: nowrap;
    transition: background 0.12s ease;
  }

  .primary:hover:not(:disabled) {
    background: var(--accent-hover);
  }

  .primary:disabled {
    opacity: 0.5;
  }

  .hint {
    overflow: hidden;
    margin: 8px 0 0;
    font-size: 11.5px;
    color: var(--text-tertiary);
    text-align: left;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .divider {
    display: flex;
    align-items: center;
    gap: 10px;
    margin: 22px 0 14px;
    font-size: 11.5px;
    color: var(--text-tertiary);
  }

  .divider::before,
  .divider::after {
    content: '';
    flex: 1;
    height: 1px;
    background: var(--border);
  }

  .secondary {
    width: 100%;
    height: 40px;
    border: 1px solid var(--border-strong);
    border-radius: 10px;
    background: var(--bg);
    font-size: 13.5px;
    font-weight: 500;
    color: var(--text);
    text-align: center;
    transition: background 0.12s ease;
  }

  .secondary:hover:not(:disabled) {
    background: var(--bg-plain);
  }

  .android-note {
    margin: 10px 0 0;
    font-size: 11.5px;
    color: var(--text-tertiary);
  }

  .error {
    margin: 12px 0 0;
    font-size: 12.5px;
    color: var(--accent-ink);
  }
</style>
