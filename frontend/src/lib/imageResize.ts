// エディタ内の画像の端（辺と角）をドラッグして大きさを変える NodeView。
// 幅と高さの比は保ち、ドラッグを終えたときにノードの width / height 属性へ px の数値で書き込む。
// 表示は幅と height:auto で行うので、height 属性は保存形式と他のビューア向けが主な役目。

import { Image } from '@tiptap/extension-image';
import { NodeSelection } from '@tiptap/pm/state';

export const MIN_IMAGE_WIDTH = 48;

export type ResizeDirection =
  | 'left'
  | 'right'
  | 'top'
  | 'bottom'
  | 'top-left'
  | 'top-right'
  | 'bottom-left'
  | 'bottom-right';

export const RESIZE_DIRECTIONS: readonly ResizeDirection[] = [
  'left',
  'right',
  'top',
  'bottom',
  'top-left',
  'top-right',
  'bottom-left',
  'bottom-right',
];

export interface ImageSize {
  width: number;
  height: number;
}

// ドラッグ中の移動量から新しい大きさを計算する。
// 左右の辺は横の移動量、上下の辺は縦の移動量で幅を決め、高さは元の比から求める。
// 角は横と縦の移動のうち大きく動いた方に合わせる。
// 幅は minWidth 以上、maxWidth 以下に収める。
export function resizeImageSize(
  direction: ResizeDirection,
  start: ImageSize,
  dx: number,
  dy: number,
  minWidth: number = MIN_IMAGE_WIDTH,
  maxWidth: number = Number.POSITIVE_INFINITY,
): ImageSize {
  if (!(start.width > 0) || !(start.height > 0)) return { width: 0, height: 0 };
  const ratio = start.width / start.height;
  const horizontal = direction.includes('left') ? -dx : direction.includes('right') ? dx : null;
  const vertical = direction.includes('top') ? -dy : direction.includes('bottom') ? dy : null;
  let width = start.width;
  if (horizontal !== null && vertical !== null) {
    const verticalDelta = vertical * ratio;
    width = start.width + (Math.abs(horizontal) >= Math.abs(verticalDelta) ? horizontal : verticalDelta);
  } else if (horizontal !== null) {
    width = start.width + horizontal;
  } else {
    width = (start.height + (vertical ?? 0)) * ratio;
  }
  const upper = Math.max(minWidth, maxWidth);
  width = Math.min(upper, Math.max(minWidth, width));
  return { width: Math.round(width), height: Math.max(1, Math.round(width / ratio)) };
}

// HTML の width 属性やノード属性から px の幅を取り出す。数値でなければ null。
export function imageWidthFromAttr(value: unknown): number | null {
  if (typeof value === 'number') {
    return Number.isFinite(value) && value > 0 ? value : null;
  }
  if (typeof value === 'string') {
    const m = /^\s*(\d+(?:\.\d+)?)\s*$/.exec(value);
    if (!m) return null;
    const n = Number(m[1]);
    return Number.isFinite(n) && n > 0 ? n : null;
  }
  return null;
}

export const ResizableImage = Image.extend({
  addNodeView() {
    return ({ node, editor, getPos }) => {
      let currentNode = node;

      const container = document.createElement('div');
      container.className = 'img-resize';
      const wrap = document.createElement('div');
      wrap.className = 'img-resize-wrap';
      const img = document.createElement('img');
      img.draggable = false;
      wrap.appendChild(img);
      container.appendChild(wrap);

      type Drag = {
        pointerId: number;
        direction: ResizeDirection;
        handle: HTMLElement;
        startX: number;
        startY: number;
        start: ImageSize;
        maxWidth: number;
        size: ImageSize;
      };
      let drag: Drag | null = null;

      function applyWidth(value: unknown) {
        const width = imageWidthFromAttr(value);
        if (width === null) img.style.removeProperty('width');
        else img.style.width = String(width) + 'px';
      }

      function applyNode(n: typeof node) {
        currentNode = n;
        const src = typeof n.attrs.src === 'string' ? n.attrs.src : '';
        if (src) {
          if (img.getAttribute('src') !== src) img.setAttribute('src', src);
        } else if (img.hasAttribute('src')) {
          img.removeAttribute('src');
        }
        for (const key of ['alt', 'title'] as const) {
          const value = n.attrs[key];
          if (typeof value === 'string' && value !== '') img.setAttribute(key, value);
          else img.removeAttribute(key);
        }
        // ドラッグ中は pointermove が付けた幅をそのままにする。
        if (!drag) applyWidth(n.attrs.width);
      }

      // 画像を置ける幅。表のセルや引用の中では親の内側の幅に合わせる。
      function availableWidth(): number {
        const parent = container.parentElement;
        if (!parent) return Math.max(MIN_IMAGE_WIDTH, editor.view.dom.clientWidth);
        const style = getComputedStyle(parent);
        const padding =
          (Number.parseFloat(style.paddingLeft) || 0) + (Number.parseFloat(style.paddingRight) || 0);
        return Math.max(MIN_IMAGE_WIDTH, parent.clientWidth - padding);
      }

      function commitSize(size: ImageSize): boolean {
        const pos = getPos();
        if (typeof pos !== 'number') return false;
        const { state } = editor.view;
        const target = state.doc.nodeAt(pos);
        if (!target || target.type !== currentNode.type) return false;
        const tr = state.tr.setNodeMarkup(pos, undefined, {
          ...target.attrs,
          width: size.width,
          height: size.height,
        });
        tr.setSelection(NodeSelection.create(tr.doc, pos));
        // 直前の文字入力と同じ Undo にまとめない。
        tr.setMeta('closeHistory', true);
        editor.view.dispatch(tr);
        return true;
      }

      function onPointerMove(e: PointerEvent) {
        const active = drag;
        if (!active || e.pointerId !== active.pointerId) return;
        e.preventDefault();
        active.size = resizeImageSize(
          active.direction,
          active.start,
          e.clientX - active.startX,
          e.clientY - active.startY,
          MIN_IMAGE_WIDTH,
          active.maxWidth,
        );
        img.style.width = String(active.size.width) + 'px';
      }

      function onPointerUp(e: PointerEvent) {
        if (!drag || e.pointerId !== drag.pointerId) return;
        stopDrag(true);
      }

      function onPointerCancel(e: PointerEvent) {
        if (!drag || e.pointerId !== drag.pointerId) return;
        stopDrag(false);
      }

      function onWindowBlur() {
        stopDrag(false);
      }

      function onLostCapture() {
        stopDrag(false);
      }

      function stopDrag(commit: boolean) {
        const active = drag;
        if (!active) return;
        drag = null;
        window.removeEventListener('pointermove', onPointerMove);
        window.removeEventListener('pointerup', onPointerUp);
        window.removeEventListener('pointercancel', onPointerCancel);
        window.removeEventListener('blur', onWindowBlur);
        active.handle.removeEventListener('lostpointercapture', onLostCapture);
        try {
          if (active.handle.hasPointerCapture(active.pointerId)) {
            active.handle.releasePointerCapture(active.pointerId);
          }
        } catch {
          // すでに解放されている場合は何もしない
        }
        container.classList.remove('is-resizing');
        // クリックしただけ（大きさが変わっていない）のときは属性を書き換えない。
        const changed =
          active.size.width !== active.start.width || active.size.height !== active.start.height;
        if (commit && changed && commitSize(active.size)) return;
        applyWidth(currentNode.attrs.width);
      }

      function onPointerDown(e: PointerEvent, direction: ResizeDirection, handle: HTMLElement) {
        if (e.button !== 0 || drag) return;
        const width = img.offsetWidth;
        const height = img.offsetHeight;
        if (!(width > 0) || !(height > 0)) return;
        e.preventDefault();
        e.stopPropagation();
        drag = {
          pointerId: e.pointerId,
          direction,
          handle,
          startX: e.clientX,
          startY: e.clientY,
          start: { width, height },
          maxWidth: availableWidth(),
          size: { width, height },
        };
        container.classList.add('is-resizing');
        try {
          handle.setPointerCapture(e.pointerId);
        } catch {
          // ポインタキャプチャが使えない環境でも window のリスナーで動かせる。
        }
        handle.addEventListener('lostpointercapture', onLostCapture);
        window.addEventListener('pointermove', onPointerMove);
        window.addEventListener('pointerup', onPointerUp);
        window.addEventListener('pointercancel', onPointerCancel);
        window.addEventListener('blur', onWindowBlur);
      }

      for (const direction of RESIZE_DIRECTIONS) {
        const handle = document.createElement('span');
        handle.className = 'img-resize-handle';
        handle.dataset.resizeHandle = direction;
        handle.setAttribute('aria-hidden', 'true');
        handle.addEventListener('pointerdown', (e) => onPointerDown(e, direction, handle));
        // pointerdown を止めても後続の mousedown が届く環境があるため、ここでも止める。
        handle.addEventListener('mousedown', (e) => {
          e.preventDefault();
          e.stopPropagation();
        });
        wrap.appendChild(handle);
      }

      applyNode(node);

      return {
        dom: container,
        update(n) {
          if (n.type !== currentNode.type) return false;
          applyNode(n);
          return true;
        },
        stopEvent(event) {
          // ファイルのドロップはエディタの handleDrop に届けたいので止めない。
          if (
            event.type !== 'pointerdown' &&
            event.type !== 'mousedown' &&
            event.type !== 'touchstart' &&
            event.type !== 'click' &&
            event.type !== 'dragstart'
          ) {
            return false;
          }
          const target = event.target;
          return target instanceof Element && target.closest('.img-resize-handle') !== null;
        },
        ignoreMutation() {
          return true;
        },
        destroy() {
          stopDrag(false);
        },
      };
    };
  },
});
