<script lang="ts">
  interface Props {
    title: string;
    hint?: string;
  }

  let { title, hint }: Props = $props();
</script>

<main class="editor-empty">
  <div class="editor-empty-inner">
    <p class="empty-title">{title}</p>
    {#if hint}
      <p class="empty-hint">{hint}</p>
    {/if}
  </div>
</main>

<style>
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
    margin: 0 0 8px;
    font-size: var(--fs-sm);
    font-weight: 600;
    color: var(--text-secondary);
  }

  .empty-hint {
    margin: 0;
    font-size: var(--fs-xs);
  }
</style>
