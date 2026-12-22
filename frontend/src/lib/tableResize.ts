import { Extension } from '@tiptap/core';
import type { Node as ProseMirrorNode } from '@tiptap/pm/model';
import { Plugin, PluginKey } from '@tiptap/pm/state';
import type { EditorView } from '@tiptap/pm/view';
import { columnResizingPluginKey, TableMap } from '@tiptap/pm/tables';

function allColumnsFixed(table: ProseMirrorNode): boolean {
  let cells = 0;
  let fixed = true;
  table.descendants((node) => {
    if (node.type.name !== 'tableCell' && node.type.name !== 'tableHeader') return true;
    cells++;
    const span = Number(node.attrs.colspan) || 1;
    const colwidth = node.attrs.colwidth;
    if (!Array.isArray(colwidth) || colwidth.length !== span || colwidth.some((w: number) => !w)) {
      fixed = false;
    }
    return false;
  });
  return cells > 0 && fixed;
}

function renderedColumnWidths(tableEl: HTMLTableElement): number[] | null {
  const row = tableEl.querySelector('tr');
  if (!row) return null;
  const widths: number[] = [];
  for (const child of Array.from(row.children)) {
    if (!(child instanceof HTMLElement)) continue;
    if (child.tagName !== 'TD' && child.tagName !== 'TH') continue;
    const span = Math.max(1, Number(child.getAttribute('colspan') || '1'));
    const width = child.getBoundingClientRect().width;
    for (let i = 0; i < span; i++) widths.push(span === 1 ? width : width / span);
  }
  return widths.length > 0 ? widths : null;
}

function normalizeColumnWidths(view: EditorView, activeHandle: number): void {
  const $cell = view.state.doc.resolve(activeHandle);
  const table = $cell.node(-1);
  if (!table || table.type.name !== 'table' || allColumnsFixed(table)) return;

  const at = view.domAtPos(activeHandle);
  const cell = at.node.childNodes[at.offset] as HTMLElement | undefined;
  const tableEl = cell?.closest?.('table') as HTMLTableElement | null | undefined;
  if (!tableEl) return;
  const widths = renderedColumnWidths(tableEl);
  if (!widths) return;

  const map = TableMap.get(table);
  if (widths.length !== map.width) return;

  const tr = view.state.tr;
  let changed = false;
  const start = $cell.start(-1);
  const seen = new Set<number>();
  for (let row = 0; row < map.height; row++) {
    for (let col = 0; col < map.width; col++) {
      const offset = map.map[row * map.width + col];
      if (seen.has(offset)) continue;
      seen.add(offset);
      const node = table.nodeAt(offset);
      if (!node) continue;
      const span = Number(node.attrs.colspan) || 1;
      const startCol = map.colCount(offset);
      const colwidth = widths
        .slice(startCol, startCol + span)
        .map((w) => Math.max(1, Math.round(w)));
      if (colwidth.length !== span) continue;
      const current = node.attrs.colwidth;
      if (
        Array.isArray(current) &&
        current.length === colwidth.length &&
        current.every((v: number, i: number) => v === colwidth[i])
      ) {
        continue;
      }
      tr.setNodeMarkup(start + offset, null, { ...node.attrs, colwidth });
      changed = true;
    }
  }
  if (!changed) return;
  // Width normalization is a layout detail: skip the undo step and the
  // autosave trigger. The drag's final commit saves the normalized widths.
  tr.setMeta('addToHistory', false);
  tr.setMeta('preventUpdate', true);
  view.dispatch(tr);
}

// Tiptap's columnResizing only writes a width for the column being dragged.
// While other columns have no explicit width, CSS distributes the remaining
// table width among them, so dragging boundary 1 and boundary 2 changes
// different neighbours and stops behaving consistently once one column is
// fixed. Freeze every column to its current pixel width before the first drag
// so every boundary resizes only the column on its left.
export const TableColumnResizeFix = Extension.create({
  name: 'tableColumnResizeFix',
  priority: 1000,

  addProseMirrorPlugins() {
    return [
      new Plugin({
        key: new PluginKey('tableColumnResizeFix'),
        props: {
          handleDOMEvents: {
            mousedown(view) {
              const resize = columnResizingPluginKey.getState(view.state);
              if (!resize || resize.activeHandle < 0 || resize.dragging) return false;
              normalizeColumnWidths(view, resize.activeHandle);
              return false;
            },
          },
        },
      }),
    ];
  },
});
