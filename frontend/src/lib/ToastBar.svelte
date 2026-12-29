<script lang="ts">
  import type { createToast } from './toast.svelte';

  interface Props {
    toast: ReturnType<typeof createToast>;
  }

  let { toast }: Props = $props();
</script>

{#if toast.message}
  <div
    class="toast"
    class:has-action={toast.action !== null}
    role="group"
    aria-label="通知"
    onmouseenter={toast.pause}
    onmouseleave={toast.resume}
    onfocusin={toast.pause}
    onfocusout={toast.resume}
  >
    <span role="status">{toast.message}</span>
    {#if toast.action}
      <button
        class="toast-action"
        aria-busy={toast.busy}
        onclick={toast.runAction}
        disabled={toast.busy}
      >
        {toast.busy ? '処理中…' : toast.action.label}
      </button>
    {/if}
  </div>
{/if}

<style>
  .toast {
    position: fixed;
    left: 50%;
    bottom: calc(24px + var(--safe-bottom));
    z-index: 100;
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 8px 16px;
    border-radius: var(--radius-pill);
    background: var(--toast-bg);
    color: var(--toast-text);
    font-size: var(--fs-sm);
    max-width: calc(100vw - 32px);
    box-shadow: var(--shadow-md);
    transform: translateX(-50%);
    animation: toast-in 0.24s var(--ease-out);
  }

  .toast > span {
    min-width: 0;
    overflow-wrap: anywhere;
  }

  .toast.has-action {
    padding: 8px 8px 8px 16px;
  }

  .toast-action {
    flex-shrink: 0;
    height: 32px;
    padding: 0 12px;
    border-radius: var(--radius-pill);
    background: var(--toast-action-bg);
    color: var(--toast-text);
    font-size: var(--fs-sm);
    font-weight: 600;
    transition: background 0.12s ease, opacity 0.12s ease;
  }

  .toast-action:hover:not(:disabled) {
    background: var(--toast-action-bg-hover);
  }

  .toast-action:disabled {
    opacity: 0.6;
  }

  @keyframes toast-in {
    from {
      opacity: 0;
      transform: translate(-50%, 10px);
    }
    to {
      opacity: 1;
      transform: translate(-50%, 0);
    }
  }

  @media (pointer: coarse) {
    .toast-action {
      height: var(--tap);
    }
  }
</style>
