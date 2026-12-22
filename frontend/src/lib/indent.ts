import { Extension, type Command } from '@tiptap/core';
import { Plugin, PluginKey } from '@tiptap/pm/state';
import type { EditorState } from '@tiptap/pm/state';

export const MAX_BLOCK_INDENT = 6;

const INDENT_TYPES = new Set(['paragraph', 'heading']);
// Paragraphs inside these blocks use the block's own nesting / layout.
const BLOCKED_ANCESTORS = new Set(['listItem', 'taskItem', 'tableCell', 'tableHeader']);

declare module '@tiptap/core' {
  interface Commands<ReturnType> {
    blockIndent: {
      indentBlock: () => ReturnType;
      outdentBlock: () => ReturnType;
      clearBlockIndent: () => ReturnType;
    };
  }
}

type BlockRef = {
  // Structural use only; keeping it loose avoids another type path for one
  // helper module.
  node: any;
  pos: number;
};

function indentValue(node: any): number {
  const value = Number(node.attrs?.indent ?? 0);
  if (!Number.isFinite(value) || value <= 0) return 0;
  return Math.min(MAX_BLOCK_INDENT, Math.trunc(value));
}

function blockedAncestor(doc: any, pos: number): boolean {
  const $pos = doc.resolve(Math.min(pos + 1, doc.content.size));
  for (let depth = $pos.depth; depth > 0; depth--) {
    if (BLOCKED_ANCESTORS.has($pos.node(depth).type.name)) return true;
  }
  return false;
}

function blockAtCursor(state: EditorState): BlockRef | null {
  if (!state.selection.empty) return null;
  const { $from } = state.selection;
  for (let depth = $from.depth; depth > 0; depth--) {
    const node = $from.node(depth);
    if (node.type.name === 'listItem' || node.type.name === 'taskItem' || node.type.name === 'codeBlock') {
      return null;
    }
    if (!INDENT_TYPES.has(node.type.name)) continue;
    const pos = $from.before(depth);
    if (blockedAncestor(state.doc, pos)) return null;
    return { node, pos };
  }
  return null;
}

function selectedBlocks(state: EditorState): BlockRef[] {
  if (state.selection.empty) {
    const block = blockAtCursor(state);
    return block ? [block] : [];
  }
  const blocks: BlockRef[] = [];
  const seen = new Set<number>();
  state.doc.nodesBetween(state.selection.from, state.selection.to, (node, pos) => {
    if (!INDENT_TYPES.has(node.type.name)) return;
    if (seen.has(pos) || blockedAncestor(state.doc, pos)) return;
    seen.add(pos);
    blocks.push({ node, pos });
  });
  return blocks;
}

const changeIndent = (delta: number): Command => ({ state, tr, dispatch }) => {
  const blocks = selectedBlocks(state);
  if (blocks.length === 0) return false;
  let changed = false;
  for (const { node, pos } of blocks) {
    const current = indentValue(node);
    const next = Math.max(0, Math.min(MAX_BLOCK_INDENT, current + delta));
    if (next === current) continue;
    tr.setNodeMarkup(pos, undefined, { ...node.attrs, indent: next });
    changed = true;
  }
  if (changed && dispatch) dispatch(tr);
  return changed;
};

const setCursorBlockIndent = (indent: number): Command => ({ state, tr, dispatch }) => {
  const block = blockAtCursor(state);
  if (!block) return false;
  if (indentValue(block.node) === indent) return true;
  if (dispatch) {
    tr.setNodeMarkup(block.pos, undefined, { ...block.node.attrs, indent });
  }
  return true;
};

export function currentBlockIndent(state: EditorState): { indent: number; empty: boolean } | null {
  const block = blockAtCursor(state);
  if (!block) return null;
  return { indent: indentValue(block.node), empty: block.node.content.size === 0 };
}

export const BlockIndent = Extension.create({
  name: 'blockIndent',

  addGlobalAttributes() {
    return [
      {
        types: ['paragraph', 'heading'],
        attributes: {
          indent: {
            default: 0,
            keepOnSplit: true,
            parseHTML: (element) => {
              const raw = Number.parseInt(element.getAttribute('data-indent') ?? '', 10);
              if (!Number.isFinite(raw) || raw <= 0) return 0;
              return Math.min(MAX_BLOCK_INDENT, raw);
            },
            renderHTML: (attributes) => {
              const value = indentValue({ attrs: attributes });
              return value > 0 ? { 'data-indent': String(value) } : {};
            },
          },
        },
      },
    ];
  },

  addCommands() {
    return {
      indentBlock: () => changeIndent(1),
      outdentBlock: () => changeIndent(-1),
      clearBlockIndent: () => setCursorBlockIndent(0),
    };
  },

  addKeyboardShortcuts() {
    return {
      Tab: () => {
        if (this.editor.view.composing) return false;
        return this.editor.commands.indentBlock();
      },
      'Shift-Tab': () => {
        if (this.editor.view.composing) return false;
        return this.editor.commands.outdentBlock();
      },
    };
  },

  addProseMirrorPlugins() {
    return [
      new Plugin({
        key: new PluginKey('blockIndentNormalize'),
        appendTransaction: (_transactions, _oldState, newState) => {
          let tr: any = null;
          newState.doc.descendants((node, pos) => {
            if (!INDENT_TYPES.has(node.type.name)) return true;
            if (indentValue(node) === 0) return true;
            if (!blockedAncestor(newState.doc, pos)) return true;
            if (!tr) tr = newState.tr;
            tr.setNodeMarkup(pos, undefined, { ...node.attrs, indent: 0 });
            return false;
          });
          return tr;
        },
      }),
    ];
  },
});
