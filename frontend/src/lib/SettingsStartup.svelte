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
    min-height: 40px;
  }

  .field-label {
    font-size: var(--fs-sm);
    color: var(--text);
  }

  .switch {
    position: relative;
    flex-shrink: 0;
    width: 40px;
    height: 24px;
    border-radius: var(--radius-pill);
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
    width: 16px;
    height: 16px;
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
    margin: 8px 0 0;
    font-size: var(--fs-xs);
    line-height: 1.65;
    color: var(--text-tertiary);
  }

  .error {
    margin: 8px 0 0;
    font-size: var(--fs-xs);
    color: var(--danger-ink);
  }

  @media (max-width: 840px) {
    .field {
      flex-wrap: wrap;
      gap: 8px;
    }
  }

  /* スイッチの見た目は変えず、指で押せる範囲だけを広げる。 */
  @media (pointer: coarse) {
    .switch {
      width: 48px;
      height: 28px;
    }

    .switch .knob {
      top: 4px;
      left: 4px;
      width: 20px;
      height: 20px;
    }

    .switch.on .knob {
      transform: translateX(20px);
    }

    .switch::after {
      content: '';
      position: absolute;
      inset: -10px;
    }
  }
</style>
