<script lang="ts">
  import { onMount } from 'svelte';
  import { ChevronDown, ChevronUp, Search, X } from '@lucide/svelte';
  import type { MemoSearch } from './editorMemoSearch.svelte';
  import { anyModalOpen } from './Modal.svelte';

  interface Props {
    search: MemoSearch;
    /** ショートカットの表示に使う修飾キーの名前。 */
    mod: string;
  }

  let { search, mod }: Props = $props();

  let inputEl = $state<HTMLInputElement | undefined>(undefined);

  // 検索バーが開くたび（開いているときの Ctrl+F も含む）入力欄へフォーカスを移し、
  // 前の検索語を選んでおく。
  $effect(() => {
    if (search.focusSeq > 0 && inputEl) {
      inputEl.focus();
      inputEl.select();
    }
  });

  // Ctrl+F / Cmd+F で検索バーを開き、検索中に Esc を押したら閉じる。
  // モーダルが開いているときはそちらのキー操作を邪魔しない。
  function onWindowKeydown(e: KeyboardEvent) {
    if (e.defaultPrevented || anyModalOpen()) return;
    if (e.key === 'Escape' && search.open) {
      // IME の変換を取り消す Esc では閉じない。
      if (e.isComposing || e.keyCode === 229) return;
      e.preventDefault();
      search.close();
      return;
    }
    if (!(e.metaKey || e.ctrlKey) || e.shiftKey || e.altKey) return;
    if (e.key.toLowerCase() !== 'f') return;
    e.preventDefault();
    search.openBar();
  }

  onMount(() => {
    window.addEventListener('keydown', onWindowKeydown);
    return () => window.removeEventListener('keydown', onWindowKeydown);
  });

  function onKeydown(e: KeyboardEvent) {
    if (e.isComposing || e.keyCode === 229) return;
    if (e.key === 'Enter') {
      e.preventDefault();
      search.step(e.shiftKey ? -1 : 1);
    } else if (e.key === 'Escape') {
      e.preventDefault();
      e.stopPropagation();
      search.close();
    }
  }
</script>

{#if search.open}
  <div class="memo-search" role="search" aria-label="メモ内を検索">
    <input
      bind:this={inputEl}
      class="memo-search-input"
      type="text"
      placeholder="メモ内を検索"
      aria-label="検索語"
      autocomplete="off"
      spellcheck="false"
      value={search.query}
      oninput={(e) => search.setQuery(e.currentTarget.value)}
      onkeydown={onKeydown}
    />
    <span class="memo-search-count" aria-live="polite">{search.countText}</span>
    <button
      class="memo-search-btn"
      type="button"
      tabindex="-1"
      aria-label="前の一致"
      title="前の一致 (Shift+Enter)"
      disabled={search.total === 0}
      onclick={() => search.step(-1)}
    >
      <ChevronUp size={16} />
    </button>
    <button
      class="memo-search-btn"
      type="button"
      tabindex="-1"
      aria-label="次の一致"
      title="次の一致 (Enter)"
      disabled={search.total === 0}
      onclick={() => search.step(1)}
    >
      <ChevronDown size={16} />
    </button>
    <button
      class="memo-search-btn"
      type="button"
      tabindex="-1"
      aria-label="検索を閉じる"
      title="検索を閉じる (Esc)"
      onclick={() => search.close()}
    >
      <X size={16} />
    </button>
  </div>
{:else}
  <button
    class="memo-search-open"
    type="button"
    aria-label="メモ内を検索"
    title={`メモ内を検索 (${mod}F)`}
    onclick={() => search.openBar()}
  >
    <Search size={16} />
  </button>
{/if}

<style>
  .memo-search {
    display: flex;
    align-items: center;
    gap: 4px;
    flex: 0 1 300px;
    min-width: 0;
    height: 32px;
    margin-left: auto;
    padding: 0 8px 0 8px;
    border-radius: var(--radius-md);
    background: var(--bg-field);
    color: var(--text-tertiary);
    transition: background 0.12s ease, box-shadow 0.12s ease;
  }

  .memo-search:focus-within {
    background: var(--bg);
    box-shadow: 0 0 0 1.5px var(--accent);
  }

  .memo-search-input {
    flex: 1;
    min-width: 0;
    border: none;
    outline: none;
    background: transparent;
    font-size: var(--fs-sm);
    color: var(--text);
  }

  .memo-search-count {
    flex-shrink: 0;
    padding: 0 8px;
    font-size: var(--fs-xs);
    font-variant-numeric: tabular-nums;
    color: var(--text-tertiary);
    white-space: nowrap;
  }

  .memo-search-btn,
  .memo-search-open {
    display: grid;
    place-items: center;
    flex-shrink: 0;
    width: 24px;
    height: 24px;
    border-radius: var(--radius-sm);
    color: var(--text-secondary);
    transition: background 0.12s ease, color 0.12s ease;
  }

  .memo-search-open {
    width: 32px;
    height: 32px;
    margin-left: auto;
    border-radius: var(--radius-sm);
  }

  .memo-search-btn:hover:not(:disabled),
  .memo-search-open:hover {
    background: var(--bg-hover);
    color: var(--text);
  }

  .memo-search-btn:disabled {
    opacity: 0.35;
  }

  @media (max-width: 840px) {
    .memo-search {
      flex-basis: auto;
      flex-grow: 1;
    }
  }

  @media (pointer: coarse) {
    .memo-search {
      height: var(--tap);
    }

    .memo-search-input {
      font-size: var(--fs-md);
    }

    .memo-search-btn,
    .memo-search-open {
      width: var(--tap);
      height: var(--tap);
    }
  }

  /* 狭い画面では検索バーをヘッダーの次の行に回し、入力欄を広く取る。 */
  @media (max-width: 840px) and (pointer: coarse) {
    .memo-search {
      flex: 1 0 100%;
      order: 3;
    }

    .memo-search-open {
      order: 3;
    }
  }
</style>
