// 表のセルの端に出る「⋯」ボタンから開くメニューの位置と、メニューで選んだ操作。

import type { Editor } from '@tiptap/core';

export type TableMenuAction =
  | 'rowBefore'
  | 'rowAfter'
  | 'colBefore'
  | 'colAfter'
  | 'rowDelete'
  | 'colDelete'
  | 'tableDelete';

export interface CellMenuPosition {
  left: number;
  top: number;
}

export function runTableAction(editor: Editor | null, action: TableMenuAction): void {
  if (!editor) return;
  const ed = editor;
  switch (action) {
    case 'rowBefore':
      ed.chain().focus().addRowBefore().run();
      break;
    case 'rowAfter':
      ed.chain().focus().addRowAfter().run();
      break;
    case 'colBefore':
      ed.chain().focus().addColumnBefore().run();
      break;
    case 'colAfter':
      ed.chain().focus().addColumnAfter().run();
      break;
    case 'rowDelete':
      ed.chain().focus().deleteRow().run();
      break;
    case 'colDelete':
      ed.chain().focus().deleteColumn().run();
      break;
    case 'tableDelete':
      ed.chain().focus().deleteTable().run();
      break;
  }
}

export function createCellMenu(getEditor: () => Editor | null) {
  let menu = $state<CellMenuPosition | null>(null);

  // セルの右端に出る3点ボタンのクリック。カーソルをそのセルへ移してメニューを開く。
  function openFromClick(e: MouseEvent) {
    const btn = (e.target as HTMLElement | null)?.closest?.('.cell-menu-btn') as HTMLElement | null;
    const ed = getEditor();
    if (!btn || !ed) return;
    e.preventDefault();
    const cell = btn.closest('td, th');
    if (!cell) return;
    const pos = ed.view.posAtDOM(cell, 0);
    ed.chain().focus().setTextSelection(pos).run();
    const rect = btn.getBoundingClientRect();
    const width = 184;
    const height = 256;
    let left = rect.right - width;
    if (left < 8) left = 8;
    let top = rect.bottom + 4;
    if (top + height > window.innerHeight) top = Math.max(8, rect.top - height - 4);
    menu = { left, top };
  }

  function run(action: TableMenuAction) {
    menu = null;
    runTableAction(getEditor(), action);
  }

  function close() {
    menu = null;
  }

  function onWindowKeydown(e: KeyboardEvent) {
    if (e.key === 'Escape' && menu && !e.defaultPrevented) {
      e.preventDefault();
      menu = null;
    }
  }

  return {
    get menu() {
      return menu;
    },
    openFromClick,
    run,
    close,
    onWindowKeydown,
  };
}

export type CellMenuState = ReturnType<typeof createCellMenu>;
