<script lang="ts">
  import type { AutostartStatus } from '../../bindings/github.com/SousiOmine/Prisma/models';

  interface Props {
    autostart: AutostartStatus | null;
    autostartBusy: boolean;
    autostartError: string;
    onToggle: () => void;
  }

  let { autostart, autostartBusy, autostartError, onToggle }: Props = $props();
</script>

{#if autostart === null && autostartError}
  <p class="error" role="alert">{autostartError}</p>
{:else if autostart}
  <div class="field">
    <span class="field-label" id="autostart-label">ログイン時に自動で起動</span>
    <button
      class="switch"
      class:on={autostart.enabled}
      role="switch"
      aria-checked={autostart.enabled}
      aria-labelledby="autostart-label"
      disabled={autostartBusy}
      onclick={onToggle}
    >
      <span class="knob"></span>
    </button>
  </div>
  <p class="hint">ログイン後はウィンドウを開かずに起動します。</p>
  {#if autostartError}
    <p class="error" role="alert">{autostartError}</p>
  {/if}
{/if}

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

  .switch {
    position: relative;
    flex-shrink: 0;
    width: 38px;
    height: 22px;
    border-radius: 999px;
    background: var(--border-strong);
    transition: background 0.16s ease;
  }

  .switch.on {
    background: var(--accent);
  }

  .switch .knob {
    position: absolute;
    top: 2px;
    left: 2px;
    width: 18px;
    height: 18px;
    border-radius: 50%;
    background: var(--on-accent);
    box-shadow: var(--shadow-sm);
    transition: transform 0.16s var(--ease-out);
  }

  .switch.on .knob {
    transform: translateX(16px);
  }

  .switch:disabled {
    opacity: 0.55;
  }

  .hint {
    margin: 10px 0 0;
    font-size: 12px;
    line-height: 1.65;
    color: var(--text-tertiary);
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
