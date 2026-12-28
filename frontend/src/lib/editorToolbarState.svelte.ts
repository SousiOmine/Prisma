// 書式ツールバーのボタン一覧と、今の選択範囲で各ボタンが押されているかを
// 読み取る処理。並び順と区切り線の位置は buildToolbarItems だけで決める。

import type { Editor } from '@tiptap/core';
import type { LucideIcon } from '@lucide/svelte';
import {
  Bold,
  Code,
  Heading2,
  ImagePlus,
  IndentDecrease,
  IndentIncrease,
  Italic,
  List,
  ListOrdered,
  ListTodo,
  Minus,
  Redo2,
  SquareCode,
  Strikethrough,
  Table2,
  TextQuote,
  Underline,
  Undo2,
} from '@lucide/svelte';

export interface ToolbarMarks {
  bold: boolean;
  italic: boolean;
  underline: boolean;
  strike: boolean;
  h2: boolean;
  bullet: boolean;
  ordered: boolean;
  task: boolean;
  quote: boolean;
  code: boolean;
  codeBlock: boolean;
  table: boolean;
  canIndent: boolean;
  canOutdent: boolean;
  canUndo: boolean;
  canRedo: boolean;
}

export type ToolbarButton = {
  kind: 'button';
  icon: LucideIcon;
  /** aria-label。各ボタンで一意なので {#each} のキーにも使う。 */
  label: string;
  title: string;
  /** トグルボタンの状態。aria-pressed と class:is-active に使う。 */
  pressed?: boolean;
  disabled?: boolean;
  run: () => void;
};

export type ToolbarItem = ToolbarButton | { kind: 'separator' };

export interface ToolbarOptions {
  getEditor: () => Editor | null;
  /** ショートカットの表示に使う修飾キーの名前。 */
  mod: string;
  onInsertTable: () => void;
  onInsertImage: () => void;
}

/** 今の選択範囲に合わせてボタンの状態を読む。編集器がまだ無ければ何もしない。 */
function readMarks(editor: Editor, marks: ToolbarMarks): void {
  marks.bold = editor.isActive('bold');
  marks.italic = editor.isActive('italic');
  marks.underline = editor.isActive('underline');
  marks.strike = editor.isActive('strike');
  marks.h2 = editor.isActive('heading', { level: 2 });
  marks.bullet = editor.isActive('bulletList');
  marks.ordered = editor.isActive('orderedList');
  marks.task = editor.isActive('taskList');
  marks.quote = editor.isActive('blockquote');
  marks.code = editor.isActive('code');
  marks.codeBlock = editor.isActive('codeBlock');
  marks.table = editor.isActive('table');
  marks.canIndent = editor.can().indentBlock();
  marks.canOutdent = editor.can().outdentBlock();
  marks.canUndo = editor.can().undo();
  marks.canRedo = editor.can().redo();
}

export function buildToolbarItems(marks: ToolbarMarks, opts: ToolbarOptions): ToolbarItem[] {
  const { getEditor, mod, onInsertTable, onInsertImage } = opts;
  return [
    {
      kind: 'button',
      icon: Undo2,
      label: '元に戻す',
      title: `元に戻す (${mod}Z)`,
      disabled: !marks.canUndo,
      run: () => getEditor()?.chain().focus().undo().run(),
    },
    {
      kind: 'button',
      icon: Redo2,
      label: 'やり直す',
      title: `やり直す (${mod}Shift+Z)`,
      disabled: !marks.canRedo,
      run: () => getEditor()?.chain().focus().redo().run(),
    },
    { kind: 'separator' },
    {
      kind: 'button',
      icon: Bold,
      label: '太字',
      title: `太字 (${mod}B)`,
      pressed: marks.bold,
      run: () => getEditor()?.chain().focus().toggleBold().run(),
    },
    {
      kind: 'button',
      icon: Italic,
      label: '斜体',
      title: `斜体 (${mod}I)`,
      pressed: marks.italic,
      run: () => getEditor()?.chain().focus().toggleItalic().run(),
    },
    {
      kind: 'button',
      icon: Underline,
      label: '下線',
      title: `下線 (${mod}U)`,
      pressed: marks.underline,
      run: () => getEditor()?.chain().focus().toggleUnderline().run(),
    },
    {
      kind: 'button',
      icon: Strikethrough,
      label: '取り消し線',
      title: '取り消し線',
      pressed: marks.strike,
      run: () => getEditor()?.chain().focus().toggleStrike().run(),
    },
    {
      kind: 'button',
      icon: Code,
      label: 'インラインコード',
      title: 'インラインコード',
      pressed: marks.code,
      run: () => getEditor()?.chain().focus().toggleCode().run(),
    },
    { kind: 'separator' },
    {
      kind: 'button',
      icon: Heading2,
      label: '見出し',
      title: '見出し',
      pressed: marks.h2,
      run: () => getEditor()?.chain().focus().toggleHeading({ level: 2 }).run(),
    },
    {
      kind: 'button',
      icon: List,
      label: '箇条書き',
      title: '箇条書き',
      pressed: marks.bullet,
      run: () => getEditor()?.chain().focus().toggleBulletList().run(),
    },
    {
      kind: 'button',
      icon: ListOrdered,
      label: '番号付きリスト',
      title: '番号付きリスト',
      pressed: marks.ordered,
      run: () => getEditor()?.chain().focus().toggleOrderedList().run(),
    },
    {
      kind: 'button',
      icon: ListTodo,
      label: 'チェックリスト',
      title: 'チェックリスト',
      pressed: marks.task,
      run: () => getEditor()?.chain().focus().toggleTaskList().run(),
    },
    {
      kind: 'button',
      icon: TextQuote,
      label: '引用',
      title: '引用',
      pressed: marks.quote,
      run: () => getEditor()?.chain().focus().toggleBlockquote().run(),
    },
    {
      kind: 'button',
      icon: SquareCode,
      label: 'コードブロック',
      title: 'コードブロック',
      pressed: marks.codeBlock,
      run: () => getEditor()?.chain().focus().toggleCodeBlock().run(),
    },
    { kind: 'separator' },
    {
      kind: 'button',
      icon: IndentDecrease,
      label: 'インデントを減らす',
      title: 'インデントを減らす (Shift+Tab)',
      disabled: !marks.canOutdent,
      run: () => getEditor()?.chain().focus().outdentBlock().run(),
    },
    {
      kind: 'button',
      icon: IndentIncrease,
      label: 'インデントを増やす',
      title: 'インデントを増やす (Tab)',
      disabled: !marks.canIndent,
      run: () => getEditor()?.chain().focus().indentBlock().run(),
    },
    { kind: 'separator' },
    {
      kind: 'button',
      icon: Minus,
      label: '区切り線',
      title: '区切り線',
      run: () => getEditor()?.chain().focus().setHorizontalRule().run(),
    },
    { kind: 'separator' },
    {
      kind: 'button',
      icon: Table2,
      label: '表を挿入',
      title: '表を挿入',
      pressed: marks.table,
      run: onInsertTable,
    },
    {
      kind: 'button',
      icon: ImagePlus,
      label: '画像を挿入',
      title: '画像を挿入',
      run: onInsertImage,
    },
  ];
}

const initialMarks: ToolbarMarks = {
  bold: false,
  italic: false,
  underline: false,
  strike: false,
  h2: false,
  bullet: false,
  ordered: false,
  task: false,
  quote: false,
  code: false,
  codeBlock: false,
  table: false,
  canIndent: false,
  canOutdent: false,
  canUndo: false,
  canRedo: false,
};

export function createEditorToolbar(opts: ToolbarOptions) {
  let marks = $state<ToolbarMarks>({ ...initialMarks });

  function refresh(): void {
    const e = opts.getEditor();
    if (!e) return;
    readMarks(e, marks);
  }

  const items = $derived(buildToolbarItems(marks, opts));

  return {
    get items() {
      return items;
    },
    refresh,
  };
}
