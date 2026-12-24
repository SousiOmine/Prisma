// タイトル欄と本文のキー操作。Enter / Tab / Shift+Tab と、字下げした行での
// Enter・Backspace の扱いをまとめる。

import type { Editor } from '@tiptap/core';
import { currentBlockIndent } from './indent';

/** IME の変換中に押されたキーか。確定前の Enter や矢印を処理しないために見る。 */
function isComposingKey(e: KeyboardEvent): boolean {
  return e.isComposing || e.keyCode === 229;
}

/** タイトル欄で Enter か Tab を押したら本文の先頭へ移る。 */
export function handleTitleKeydown(e: KeyboardEvent, editor: Editor | null): void {
  if (isComposingKey(e)) return;
  if (e.key === 'Enter') {
    e.preventDefault();
    editor?.commands.focus('start');
  } else if (e.key === 'Tab' && !e.shiftKey && !e.ctrlKey && !e.metaKey && !e.altKey) {
    e.preventDefault();
    editor?.commands.focus('start');
  }
}

// Keep Tab inside the editor content. Tiptap handles Tab in lists and
// tables first; elsewhere Tab indents the current block or selection and
// Shift+Tab outdents. At indent 0, Shift+Tab still goes back to the title.
export function handleEditorKeydown(e: KeyboardEvent): void {
  const isTab = e.key === 'Tab' || e.key === 'ISO_Left_Tab';
  if (!isTab || isComposingKey(e) || e.ctrlKey || e.metaKey || e.altKey) return;
  if (e.defaultPrevented) return;
  const target = e.target as HTMLElement | null;
  if (target?.closest('input, textarea, select, button')) return;
  const backwards = e.shiftKey || e.key === 'ISO_Left_Tab';
  if (backwards) return;
  // Tiptap のショートカットが処理しなかった Tab でフォーカスを逃がさない。
  e.preventDefault();
}

// Enter on an empty indented line and Backspace at the start of an indented
// line clear the indentation before the normal editor handling runs.
export function handleEditorKeydownCapture(e: KeyboardEvent, editor: Editor | null): void {
  if (e.key !== 'Enter' && e.key !== 'Backspace') return;
  if (isComposingKey(e) || e.ctrlKey || e.metaKey || e.altKey || e.shiftKey) return;
  const target = e.target as HTMLElement | null;
  if (target?.closest('input, textarea, select, button')) return;
  if (!editor) return;
  const info = currentBlockIndent(editor.state);
  if (!info || info.indent <= 0) return;
  if (e.key === 'Enter') {
    // 空の字下げ行では字下げだけを先に外し、通常の Enter 処理へ渡す。
    if (info.empty) editor.commands.clearBlockIndent();
    return;
  }
  if (editor.state.selection.$from.parentOffset === 0 && editor.commands.outdentBlock()) {
    e.preventDefault();
    e.stopPropagation();
  }
}
