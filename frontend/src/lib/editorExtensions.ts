// エディタ本体（EditorPane）とゴミ箱の本文プレビュー（TrashPane）で共通の
// Tiptap 拡張セット。両者の違いは引数だけで表し、スキーマは常に同じにする。

import type { Extensions } from '@tiptap/core';
import StarterKit from '@tiptap/starter-kit';
import { TaskItem, TaskList } from '@tiptap/extension-list';
import { Image } from '@tiptap/extension-image';
import { TableKit } from '@tiptap/extension-table';
import { Placeholder } from '@tiptap/extensions';
import { ResizableImage } from './imageResize';
import { BlockIndent } from './indent';
import { TableCellMenu } from './tableCellMenu';
import { TableColumnResizeFix } from './tableResize';
import { MemoSearchHighlight } from './memoSearchHighlight';

export interface EditorExtensionsOptions {
  /**
   * 表の列幅をドラッグで変えられるようにする。編集用だけ true。
   * 列幅の補正（TableColumnResizeFix）とセルの「⋯」メニュー（TableCellMenu）も
   * これに合わせて付く。
   */
  resizableTables?: boolean;
  /** 画像の端をドラッグして大きさを変えられるようにする。編集用だけ true。 */
  resizableImages?: boolean;
  /** 本文が空のときに出す文言。省略するとプレースホルダーは出さない。 */
  placeholder?: string;
  /** メモ内検索の一致を強調する。編集用だけ true。 */
  memoSearch?: boolean;
}

export function createEditorExtensions(options: EditorExtensionsOptions = {}): Extensions {
  const { resizableTables = false, resizableImages = false, placeholder, memoSearch = false } = options;
  const extensions: Extensions = [
    StarterKit.configure({
      heading: { levels: [1, 2, 3] },
      link: { openOnClick: false, autolink: true },
    }),
    BlockIndent,
    TaskList,
    TaskItem.configure({ nested: true }),
    TableKit.configure({ table: { resizable: resizableTables } }),
  ];
  if (resizableTables) extensions.push(TableColumnResizeFix);
  // data:image/ の貼り付け画像も受け入れ、添付へ移せるようにする。
  extensions.push(
    resizableImages
      ? ResizableImage.configure({ allowBase64: true })
      : Image.configure({ allowBase64: true }),
  );
  if (resizableTables) extensions.push(TableCellMenu);
  if (placeholder) extensions.push(Placeholder.configure({ placeholder }));
  if (memoSearch) extensions.push(MemoSearchHighlight);
  return extensions;
}
