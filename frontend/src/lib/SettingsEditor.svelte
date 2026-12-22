<script lang="ts">
  interface Props {
    value: 'compress' | 'original';
    onChange: (next: 'compress' | 'original') => void;
  }

  let { value, onChange }: Props = $props();

  const choices: { value: 'compress' | 'original'; label: string; desc: string }[] = [
    {
      value: 'compress',
      label: '自動で圧縮する',
      desc: '長辺1920pxに収まるように縮小し、JPEGやPNGなどに変換して保存し直します。アニメーションGIFとWebPはそのまま保存します。',
    },
    {
      value: 'original',
      label: '元の画質のまま添付する',
      desc: '画像を変換せず、そのまま保存します。',
    },
  ];
</script>

<div class="group" role="group" aria-labelledby="image-quality-label">
  <span class="group-label" id="image-quality-label">画像の添付</span>
  <div class="options">
    {#each choices as c (c.value)}
      <button
        class="option"
        class:selected={value === c.value}
        aria-pressed={value === c.value}
        onclick={() => value !== c.value && onChange(c.value)}
      >
        <span class="dot" aria-hidden="true"></span>
        <span class="text">
          <span class="name">{c.label}</span>
          <span class="desc">{c.desc}</span>
        </span>
      </button>
    {/each}
  </div>
</div>

<style>
  .group {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .group-label {
    font-size: 13.5px;
    color: var(--text);
  }

  .options {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }

  .option {
    display: flex;
    align-items: flex-start;
    gap: 10px;
    padding: 10px 12px;
    border: 1px solid var(--border);
    border-radius: 10px;
    text-align: left;
    transition: background 0.1s ease, border-color 0.1s ease;
  }

  .option:hover {
    background: var(--bg-hover);
  }

  .option.selected {
    border-color: var(--accent);
    background: var(--accent-soft);
  }

  .dot {
    flex-shrink: 0;
    width: 16px;
    height: 16px;
    margin-top: 2px;
    border: 1.5px solid var(--border-strong);
    border-radius: 50%;
    background: var(--bg);
  }

  .option.selected .dot {
    border: 5px solid var(--accent);
  }

  .text {
    display: flex;
    flex-direction: column;
    gap: 3px;
    min-width: 0;
  }

  .name {
    font-size: 13px;
    color: var(--text);
  }

  .desc {
    font-size: 12px;
    line-height: 1.6;
    color: var(--text-secondary);
  }
</style>
