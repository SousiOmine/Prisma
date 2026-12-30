<script module lang="ts">
  // 開いている Modal の重なり順。Escape やフォーカスの扱いは最前面の1つだけが行う。
  const modalStack: number[] = [];
  const modalEntries = new Map<number, { overlay: HTMLElement; dialog: HTMLElement }>();
  // 背景として inert にした要素と、もともと inert だったかどうか。
  const inertedElements = new Map<Element, boolean>();
  let nextModalId = 0;
  let inertObserver: MutationObserver | null = null;

  const FOCUSABLE_SELECTOR = [
    'a[href]',
    'area[href]',
    'button:not([disabled])',
    'input:not([disabled]):not([type="hidden"])',
    'select:not([disabled])',
    'textarea:not([disabled])',
    'iframe',
    'object',
    'embed',
    '[contenteditable="true"]',
    '[tabindex]:not([tabindex="-1"])',
  ].join(',');

  function focusableElements(root: HTMLElement): HTMLElement[] {
    return Array.from(root.querySelectorAll<HTMLElement>(FOCUSABLE_SELECTOR)).filter(
      (el) =>
        el.tabIndex >= 0 &&
        !el.hasAttribute('disabled') &&
        el.getAttribute('aria-hidden') !== 'true' &&
        el.getClientRects().length > 0,
    );
  }

  function topEntry() {
    const id = modalStack[modalStack.length - 1];
    return id === undefined ? undefined : modalEntries.get(id);
  }

  function isTopmost(id: number) {
    return modalStack.length > 0 && modalStack[modalStack.length - 1] === id;
  }

  /** モーダルが1つでも開いているか。外の画面がキー操作を横取りしないために見る。 */
  export function anyModalOpen(): boolean {
    return modalStack.length > 0;
  }

  // 最前面のダイアログ以外（アプリ本体・下に重なった Modal・トーストなど）を
  // inert にして、マウスもキーボードも届かないようにする。
  function syncInert() {
    const desired = new Set<Element>();
    const observeParents = new Set<Element>();
    const top = topEntry();
    if (top) {
      let node: Element = top.overlay;
      while (node.parentElement) {
        const parent = node.parentElement;
        if (parent === document.documentElement) break;
        observeParents.add(parent);
        for (const sibling of Array.from(parent.children)) {
          if (sibling !== node) desired.add(sibling);
        }
        if (parent === document.body) break;
        node = parent;
      }
    }

    for (const [el, wasInert] of Array.from(inertedElements)) {
      if (desired.has(el)) continue;
      if (!wasInert) el.removeAttribute('inert');
      inertedElements.delete(el);
    }
    for (const el of desired) {
      if (inertedElements.has(el)) continue;
      const wasInert = el.hasAttribute('inert');
      inertedElements.set(el, wasInert);
      if (!wasInert) el.setAttribute('inert', '');
    }

    // 開いている間にトーストなどが増えたら、それも inert にする。
    if (!inertObserver && observeParents.size > 0 && typeof MutationObserver !== 'undefined') {
      inertObserver = new MutationObserver(() => syncInert());
    }
    inertObserver?.disconnect();
    if (inertObserver) {
      for (const parent of observeParents) inertObserver.observe(parent, { childList: true });
    }
  }

  function registerModal(id: number, overlay: HTMLElement, dialog: HTMLElement) {
    modalEntries.set(id, { overlay, dialog });
    const existing = modalStack.indexOf(id);
    if (existing >= 0) modalStack.splice(existing, 1);
    modalStack.push(id);
    syncInert();
  }

  function unregisterModal(id: number) {
    const index = modalStack.indexOf(id);
    if (index >= 0) modalStack.splice(index, 1);
    modalEntries.delete(id);
    syncInert();
  }
</script>

<script lang="ts">
  import { onMount, type Snippet } from 'svelte';

  interface Props {
    onClose: () => void;
    busy?: boolean;
    role?: 'dialog' | 'alertdialog';
    labelledby?: string;
    describedby?: string;
    label?: string;
    zIndex?: number;
    width?: string;
    height?: string;
    maxHeight?: string;
    padding?: string;
    overflow?: string;
    overflowY?: string;
    dialogClass?: string;
    dialogStyle?: string;
    animateOverlay?: boolean;
    narrowPadding?: boolean;
    /** 画面いっぱいに広げる。スマホの設定画面で使う。 */
    fullscreen?: boolean;
    children: Snippet;
  }

  let {
    onClose,
    busy = false,
    role = 'dialog',
    labelledby,
    describedby,
    label,
    zIndex,
    width,
    height,
    maxHeight,
    padding,
    overflow,
    overflowY,
    dialogClass = '',
    dialogStyle = '',
    animateOverlay = true,
    narrowPadding = false,
    fullscreen = false,
    children,
  }: Props = $props();

  // 開く前のフォーカス先。閉じたときにここへ戻す。子の onMount が先に
  // フォーカスを動かしても取り違えないよう、マウント前に覚えておく。
  const previousFocus =
    typeof document !== 'undefined' && document.activeElement instanceof HTMLElement
      ? document.activeElement
      : null;
  const modalId = nextModalId++;

  let overlayEl = $state<HTMLDivElement | null>(null);
  let dialogEl = $state<HTMLDivElement | null>(null);

  const overlayStyle = $derived.by(() => {
    const declarations: string[] = [];
    if (zIndex !== undefined) declarations.push(`z-index:${zIndex}`);
    if (!animateOverlay) declarations.push('animation:none');
    return declarations.join(';');
  });

  const dialogStyleAttr = $derived.by(() => {
    const declarations: string[] = [];
    if (width) declarations.push(`width:${width}`);
    if (height) declarations.push(`height:${height}`);
    if (maxHeight) declarations.push(`max-height:${maxHeight}`);
    if (padding) declarations.push(`padding:${padding}`);
    if (overflow) declarations.push(`overflow:${overflow}`);
    if (overflowY) declarations.push(`overflow-y:${overflowY}`);
    if (overflowY === 'auto') declarations.push('scrollbar-gutter:stable');
    if (dialogStyle) declarations.push(dialogStyle);
    return declarations.join(';');
  });

  onMount(() => {
    if (overlayEl && dialogEl) registerModal(modalId, overlayEl, dialogEl);
    focusInitial();
    return () => {
      unregisterModal(modalId);
      if (
        previousFocus &&
        previousFocus !== document.body &&
        previousFocus.isConnected &&
        !previousFocus.hasAttribute('disabled') &&
        !previousFocus.closest('[inert]')
      ) {
        previousFocus.focus({ preventScroll: true });
      }
    };
  });

  function focusInitial() {
    const dialog = dialogEl;
    if (!dialog) return;
    if (document.activeElement instanceof Node && dialog.contains(document.activeElement)) return;
    const target = focusableElements(dialog)[0] ?? dialog;
    target.focus({ preventScroll: true });
  }

  function trapTab(e: KeyboardEvent) {
    const dialog = dialogEl;
    if (!dialog) return;
    const items = focusableElements(dialog);
    if (items.length === 0) {
      e.preventDefault();
      dialog.focus({ preventScroll: true });
      return;
    }
    const active = document.activeElement;
    const inside = active instanceof Node && active !== dialog && dialog.contains(active);
    const first = items[0];
    const last = items[items.length - 1];
    if (e.shiftKey) {
      if (!inside || active === first) {
        e.preventDefault();
        last.focus();
      }
    } else if (!inside || active === last) {
      e.preventDefault();
      first.focus();
    }
  }

  function onKeydown(e: KeyboardEvent) {
    if (!isTopmost(modalId)) return;
    if (e.key === 'Escape') {
      // IME の変換確定で閉じてしまわないようにする。
      if (e.isComposing || e.keyCode === 229) return;
      if (!busy) {
        e.preventDefault();
        onClose();
      }
      return;
    }
    if (e.key === 'Tab') trapTab(e);
  }

  // フォーカスがダイアログの外へ出ようとしたら引き戻す。
  function onFocusIn(e: FocusEvent) {
    if (!isTopmost(modalId)) return;
    const dialog = dialogEl;
    if (!dialog) return;
    if (e.target instanceof Node && dialog.contains(e.target)) return;
    const target = focusableElements(dialog)[0] ?? dialog;
    target.focus({ preventScroll: true });
  }
</script>

<svelte:window onkeydown={onKeydown} onfocusin={onFocusIn} />

<div
  bind:this={overlayEl}
  class="overlay"
  class:narrow-padding={narrowPadding}
  class:fullscreen
  role="presentation"
  style={overlayStyle}
  onclick={(e) => {
    if (e.target === e.currentTarget && !busy) onClose();
  }}
>
  <div
    bind:this={dialogEl}
    class="dialog {dialogClass}"
    {role}
    aria-modal="true"
    aria-labelledby={labelledby}
    aria-describedby={describedby}
    aria-label={label}
    tabindex="-1"
    style={dialogStyleAttr}
  >
    {@render children()}
  </div>
</div>

<style>
  .overlay {
    animation: overlay-in 0.16s ease-out;
    position: fixed;
    inset: 0;
    z-index: 70;
    display: grid;
    place-items: center;
    /* position: fixed は #app のセーフエリア余白の外に出るため、ここでも同じ余白を確保する。 */
    padding: calc(24px + var(--safe-top)) calc(24px + var(--safe-right))
      calc(24px + var(--safe-bottom)) calc(24px + var(--safe-left));
    background: var(--overlay);
  }

  .dialog {
    animation: dialog-in 0.22s var(--ease-out);
    position: relative;
    width: min(400px, 100%);
    padding: 24px 24px 16px;
    border-radius: var(--radius-xl);
    background: var(--bg);
    box-shadow: var(--shadow-md);
  }

  .dialog:focus {
    outline: none;
  }

  @media (max-width: 840px) {
    .overlay.narrow-padding {
      padding: calc(16px + var(--safe-top)) calc(16px + var(--safe-right))
        calc(16px + var(--safe-bottom)) calc(16px + var(--safe-left));
    }
  }

  /* 全画面表示。余白は中の画面がセーフエリアぶんを自分で確保する。 */
  .overlay.fullscreen {
    padding: 0;
    background: var(--bg);
  }

  .overlay.fullscreen .dialog {
    width: 100%;
    height: 100%;
    max-height: none;
    border-radius: 0;
    box-shadow: none;
    animation: none;
  }
</style>
