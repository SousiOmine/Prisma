<script lang="ts">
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
    <img class="mark" src="/symbol.png" alt="" width="56" height="56" />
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
    display: block;
    width: 56px;
    height: 56px;
    margin: 0 auto 14px;
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-ring), var(--shadow-sm);
  }

  h1 {
    margin: 0;
    font-size: var(--fs-2xl);
    font-weight: 700;
    letter-spacing: -0.02em;
  }

  .lead {
    margin: 8px 0 32px;
    font-size: var(--fs-sm);
    color: var(--text-secondary);
  }

  .field-label {
    display: block;
    margin-bottom: 8px;
    text-align: left;
    font-size: var(--fs-sm);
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
    border-radius: var(--radius-md);
    background: var(--bg);
    font-size: var(--fs-sm);
    outline: none;
  }

  input:focus {
    border-color: var(--accent);
    box-shadow: 0 0 0 3px var(--accent-soft);
  }

  .primary {
    height: 40px;
    padding: 0 24px;
    border-radius: var(--radius-md);
    background: var(--confirm);
    color: var(--on-accent);
    font-size: var(--fs-sm);
    font-weight: 600;
    white-space: nowrap;
    transition: background 0.12s ease;
  }

  .primary:hover:not(:disabled) {
    background: var(--confirm-hover);
  }

  .primary:disabled {
    opacity: 0.5;
  }

  .hint {
    overflow: hidden;
    margin: 8px 0 0;
    font-size: var(--fs-xs);
    color: var(--text-tertiary);
    text-align: left;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .divider {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 24px 0 16px;
    font-size: var(--fs-xs);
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
    border-radius: var(--radius-md);
    background: var(--bg);
    font-size: var(--fs-sm);
    font-weight: 500;
    color: var(--text);
    text-align: center;
    transition: background 0.12s ease;
  }

  .secondary:hover:not(:disabled) {
    background: var(--bg-plain);
  }

  .android-note {
    margin: 8px 0 0;
    font-size: var(--fs-xs);
    color: var(--text-tertiary);
  }

  .error {
    margin: 12px 0 0;
    font-size: var(--fs-xs);
    color: var(--danger-ink);
  }

  @media (pointer: coarse) {
    input,
    .primary,
    .secondary {
      height: var(--tap);
    }
  }
</style>
