<script lang="ts">
  import { X } from '@lucide/svelte';
  import type { MemoTags } from './memoTags.svelte';

  interface Props {
    tagState: MemoTags;
  }

  let { tagState }: Props = $props();

  let inputEl = $state<HTMLInputElement | undefined>(undefined);
  let suggestEl = $state<HTMLDivElement | undefined>(undefined);

  $effect(() => {
    if (tagState.editing && inputEl) {
      inputEl.focus();
    }
  });

  // 矢印キーで選んだ候補が隠れていたら見える位置まで送る。
  $effect(() => {
    if (tagState.active < 0 || !suggestEl) return;
    const el = suggestEl.querySelector(`#tag-opt-${tagState.active}`);
    el?.scrollIntoView({ block: 'nearest' });
  });
</script>

<div class="tag-row">
  {#each tagState.tags as tag (tag)}
    <span class="tag-chip">
      <span class="tag-name">#{tag}</span>
      <button
        class="tag-remove"
        type="button"
        aria-label={`${tag}を外す`}
        title="タグを外す"
        onclick={() => tagState.remove(tag)}
      >
        <X size={12} strokeWidth={2.4} />
      </button>
    </span>
  {/each}
  {#if tagState.editing}
    <span class="tag-edit">
      <input
        bind:this={inputEl}
        class="tag-input"
        type="text"
        role="combobox"
        aria-label="タグを入力"
        aria-autocomplete="list"
        aria-expanded={tagState.suggestions.length > 0}
        aria-controls="tag-suggest-list"
        aria-activedescendant={tagState.active >= 0 && tagState.active < tagState.suggestions.length
          ? `tag-opt-${tagState.active}`
          : undefined}
        placeholder="タグ名を入力"
        value={tagState.input}
        oninput={(e) => tagState.setInput(e.currentTarget.value)}
        onkeydown={(e) => tagState.onKeydown(e)}
        onblur={() => tagState.onBlur()}
      />
      {#if tagState.suggestions.length > 0}
        <div class="tag-suggest" id="tag-suggest-list" role="listbox" aria-label="タグの候補" bind:this={suggestEl}>
          {#each tagState.suggestions as s, i (s)}
            <button
              id={`tag-opt-${i}`}
              class="tag-suggest-item"
              class:active={i === tagState.active}
              type="button"
              role="option"
              aria-selected={i === tagState.active}
              onmousedown={(e) => e.preventDefault()}
              onclick={() => {
                tagState.pickSuggestion(s);
                inputEl?.focus();
              }}
            >
              #{s}
            </button>
          {/each}
        </div>
      {/if}
    </span>
  {:else}
    <button class="tag-add" type="button" onclick={() => tagState.startEditing()}>タグを追加</button>
  {/if}
</div>

<style>
  /* タグ行はタイトルの下に薄い文字だけで置き、追加の合図も文字にする。 */
  .tag-row {
    position: relative;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 2px 10px;
    min-height: 22px;
    margin: -2px 0 12px;
    font-size: 12.5px;
    line-height: 1.5;
  }

  .tag-chip {
    display: inline-flex;
    align-items: center;
    gap: 1px;
    min-width: 0;
    color: var(--text-secondary);
  }

  .tag-name {
    overflow-wrap: anywhere;
  }

  .tag-remove {
    display: grid;
    flex-shrink: 0;
    place-items: center;
    width: 18px;
    height: 18px;
    border-radius: 50%;
    color: var(--text-tertiary);
    opacity: 0.55;
    transition: opacity 0.12s ease, background 0.12s ease, color 0.12s ease;
  }

  .tag-remove:hover,
  .tag-remove:focus-visible {
    background: var(--bg-hover);
    color: var(--text);
    opacity: 1;
  }

  .tag-add {
    padding: 0;
    border: none;
    background: none;
    font: inherit;
    color: var(--text-tertiary);
    transition: color 0.12s ease;
  }

  .tag-add:hover,
  .tag-add:focus-visible {
    color: var(--text-secondary);
  }

  .tag-edit {
    display: inline-flex;
    min-width: 0;
  }

  .tag-input {
    width: 150px;
    height: 22px;
    padding: 0;
    border: none;
    border-bottom: 1px solid var(--border-strong);
    outline: none;
    background: transparent;
    font: inherit;
    color: var(--text);
  }

  .tag-input::placeholder {
    color: var(--text-tertiary);
    opacity: 0.8;
  }

  .tag-suggest {
    position: absolute;
    top: calc(100% + 4px);
    left: 0;
    z-index: 30;
    min-width: 170px;
    max-width: 100%;
    max-height: 220px;
    overflow-y: auto;
    padding: 4px;
    border: 1px solid var(--border);
    border-radius: 10px;
    background: var(--bg);
    box-shadow: var(--shadow-md);
    animation: menu-in 0.15s var(--ease-out);
  }

  .tag-suggest-item {
    display: block;
    width: 100%;
    padding: 6px 9px;
    border-radius: 7px;
    font-size: 12.5px;
    color: var(--text);
    text-align: left;
    overflow-wrap: anywhere;
  }

  .tag-suggest-item:hover,
  .tag-suggest-item.active {
    background: var(--bg-hover);
  }

  @media (pointer: coarse) {
    .tag-remove {
      width: 26px;
      height: 26px;
      opacity: 0.8;
    }

    .tag-add {
      padding: 7px 0;
    }

    .tag-input {
      height: 28px;
    }
  }
</style>
