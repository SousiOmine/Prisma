<script lang="ts">
  import type { WebClipSettings } from '../../bindings/github.com/SousiOmine/Prisma/internal/core/models';

  interface Props {
    webClip: WebClipSettings | null;
    clipError: string;
    clipSaving: boolean;
    clipClearing: boolean;
    onSelect: (raw: string) => void;
    onClearTokens: () => void;
  }

  let { webClip, clipError, clipSaving, clipClearing, onSelect, onClearTokens }: Props = $props();

  const clipKey = $derived.by(() => {
    if (!webClip || !webClip.storedLibraryId) return '';
    return webClip.storedLibraryId + '\n' + (webClip.storedNotebookId ?? '');
  });

  // 既定の「Webクリップ」は専用の選択肢にまとめ、同じ名前のノートブックを二重に並べない。
  const clipChoices = $derived.by(() => {
    if (!webClip) return [];
    const dest = webClip.destination;
    return (webClip.choices ?? []).filter(
      (c) =>
        !(
          dest &&
          dest.isDefault &&
          c.notebookId !== '' &&
          c.libraryId === dest.libraryId &&
          c.notebookId === dest.notebookId
        ),
    );
  });

  const multiLibrary = $derived.by(() => new Set(clipChoices.map((c) => c.libraryId)).size > 1);
  const pairedNames = $derived.by(() => (webClip?.clients ?? []).join('、'));

  function choiceLabel(c: { libraryName: string; notebookId: string; notebookName: string; relPath: string }): string {
    const name = c.notebookId ? c.relPath : c.notebookName;
    return multiLibrary ? `${c.libraryName} / ${name}` : name;
  }
</script>

<div class="field">
  <label class="field-label" for="clip-destination">保存先</label>
  <select
    id="clip-destination"
    class="select"
    value={clipKey}
    disabled={!webClip || clipSaving}
    onchange={(e) => onSelect(e.currentTarget.value)}
  >
    <option value="">Webクリップ（既定）</option>
    {#each clipChoices as c (c.libraryId + '\n' + c.notebookId)}
      <option value={c.libraryId + '\n' + c.notebookId}>{choiceLabel(c)}</option>
    {/each}
  </select>
</div>

{#if webClip && webClip.pairedCount > 0}
  <div class="field">
    <span class="field-label">接続中のブラウザ</span>
    <span class="paired">
      <span class="paired-names" title={pairedNames}>{pairedNames}</span>
      <button class="text-button" onclick={onClearTokens} disabled={clipClearing}>
        {clipClearing ? '解除中…' : '接続を解除'}
      </button>
    </span>
  </div>
{/if}
{#if clipError}
  <p class="error" role="alert">{clipError}</p>
{/if}

<style>
  .field {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    min-height: 36px;
  }

  .field + .field {
    margin-top: 10px;
  }

  .field-label {
    font-size: 13.5px;
    color: var(--text);
  }

  .select {
    min-width: 0;
    max-width: 240px;
    height: 30px;
    padding: 0 8px;
    border: 1px solid var(--border);
    border-radius: 8px;
    background: var(--bg-field);
    color: var(--text);
    font-size: 12.5px;
    text-overflow: ellipsis;
  }

  .select:disabled {
    opacity: 0.55;
  }

  .paired {
    display: flex;
    align-items: center;
    justify-content: flex-end;
    gap: 10px;
    min-width: 0;
  }

  .paired-names {
    min-width: 0;
    overflow: hidden;
    color: var(--text-secondary);
    font-size: 12.5px;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .text-button {
    flex-shrink: 0;
    padding: 4px 6px;
    border-radius: 6px;
    font-size: 12px;
    color: var(--accent-ink);
  }

  .text-button:hover:not(:disabled) {
    background: var(--bg-hover);
  }

  .error {
    margin: 10px 0 0;
    font-size: 12px;
    color: var(--accent-ink);
  }

  @media (max-width: 840px) {
    .field {
      flex-wrap: wrap;
      gap: 8px;
    }
  }
</style>
