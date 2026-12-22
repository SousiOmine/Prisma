<script lang="ts">
  interface Props {
    value: 'compress' | 'original';
    onChange: (next: 'compress' | 'original') => void;
  }

  let { value, onChange }: Props = $props();

  const choices: { value: 'compress' | 'original'; label: string; desc: string }[] = [
    {
      value: 'compress',
      label: '自動で圧縮する（既定）',
      desc: '長辺1920pxに収まるように縮小し、WebPなどに変換して保存し直します。アニメーションGIF・APNGとWebPはそのまま保存します。',
    },
    {
      value: 'original',
      label: '元の画質のまま添付する',
      desc: '画像を変換せず、そのまま保存します。',
    },
  ];

  const current = $derived(choices.find((c) => c.value === value) ?? choices[0]);
</script>

<div class="field">
  <label class="field-label" for="image-quality">画像の添付</label>
  <select
    id="image-quality"
    class="select"
    value={value}
    onchange={(e) => onChange(e.currentTarget.value as 'compress' | 'original')}
  >
    {#each choices as c (c.value)}
      <option value={c.value}>{c.label}</option>
    {/each}
  </select>
</div>
<p class="hint">{current.desc}</p>

<style>
  .field {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    min-height: 36px;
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

  .hint {
    margin: 10px 0 0;
    font-size: 12px;
    line-height: 1.65;
    color: var(--text-tertiary);
  }

  @media (max-width: 840px) {
    .field {
      flex-wrap: wrap;
      gap: 8px;
    }
  }
</style>
