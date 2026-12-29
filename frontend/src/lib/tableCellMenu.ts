// Adds a "⋯" button at the right edge of every table cell as a ProseMirror
// widget decoration. CSS shows it while the cell is hovered; EditorPane
// handles the click and opens the cell menu.

import { Extension } from '@tiptap/core';
import { Plugin, PluginKey } from '@tiptap/pm/state';
import { Decoration, DecorationSet } from '@tiptap/pm/view';

const dots =
  '<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="5" cy="12" r="1"/><circle cx="12" cy="12" r="1"/><circle cx="19" cy="12" r="1"/></svg>';

export const TableCellMenu = Extension.create({
  name: 'tableCellMenu',

  addProseMirrorPlugins() {
    return [
      new Plugin({
        key: new PluginKey('tableCellMenu'),
        props: {
          decorations(state) {
            const decorations: Decoration[] = [];
            state.doc.descendants((node, pos) => {
              if (node.type.name !== 'tableCell' && node.type.name !== 'tableHeader') return true;
              decorations.push(
                Decoration.widget(
                  pos + node.nodeSize - 1,
                  () => {
                    const btn = document.createElement('button');
                    btn.type = 'button';
                    btn.className = 'cell-menu-btn';
                    btn.tabIndex = -1;
                    btn.setAttribute('aria-label', 'セルのメニュー');
                    btn.innerHTML = dots;
                    return btn;
                  },
                  { key: `cell-menu-${pos}`, side: 1, stopEvent: () => true },
                ),
              );
              return false;
            });
            return DecorationSet.create(state.doc, decorations);
          },
        },
      }),
    ];
  },
});
