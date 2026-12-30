<script lang="ts">
  interface Props {
    value: 'compress' | 'original';
    onChange: (next: 'compress' | 'original') => void;
  }

  let { value, onChange }: Props = $props();

  const choices: { value: 'compress' | 'original'; label: string }[] = [
    { value: 'compress', label: '自動で圧縮（既定）' },
    { value: 'original', label: '元の画質のまま' },
  ];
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

<style>
  .field {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    min-height: 40px;
  }

  .field-label {
    font-size: var(--fs-sm);
    color: var(--text);
  }

  .select {
    min-width: 0;
    max-width: 328px;
    height: 32px;
    padding: 0 8px;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--bg-field);
    color: var(--text);
    font-size: var(--fs-sm);
    text-overflow: ellipsis;
  }

  @media (max-width: 840px) {
    .field {
      flex-wrap: wrap;
      gap: 8px;
    }
  }

  @media (pointer: coarse) {
    .select {
      height: var(--tap);
      font-size: var(--fs-md);
    }
  }
</style>
