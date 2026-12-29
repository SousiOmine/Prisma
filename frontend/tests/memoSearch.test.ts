import { describe, expect, test } from 'bun:test';
import { getSchema } from '@tiptap/core';
import { createEditorExtensions } from '../src/lib/editorExtensions';
import { findMatches, stepMatch } from '../src/lib/memoSearch';

const schema = getSchema(createEditorExtensions({ resizableTables: true, resizableImages: true, memoSearch: true }));

function docOf(...blocks: any[]) {
  return schema.nodeFromJSON({ type: 'doc', content: blocks });
}
function para(text: string) {
  return { type: 'paragraph', content: text ? [{ type: 'text', text }] : [] };
}
function textAt(doc: any, from: number, to: number): string {
  return doc.textBetween(from, to, '');
}

describe('findMatches', () => {
  test('段落の中の一致を文書内の位置で返す', () => {
    const doc = docOf(para('りんごとみかんとりんご'));
    const matches = findMatches(doc, 'りんご');
    expect(matches.length).toBe(2);
    expect(matches.map((m) => textAt(doc, m.from, m.to))).toEqual(['りんご', 'りんご']);
    expect(matches[0].from).toBe(1);
  });

  test('大文字と小文字を区別しない', () => {
    const doc = docOf(para('Hello hello HELLO'));
    expect(findMatches(doc, 'hello').length).toBe(3);
  });

  test('見出し・リスト・表のセル・コードブロックも探す', () => {
    const doc = docOf(
      { type: 'heading', attrs: { level: 2 }, content: [{ type: 'text', text: '見出しの語' }] },
      { type: 'bulletList', content: [{ type: 'listItem', content: [para('箇条書きの語')] }] },
      {
        type: 'table',
        content: [
          { type: 'tableRow', content: [{ type: 'tableCell', content: [para('セルの語')] }] },
        ],
      },
      { type: 'codeBlock', content: [{ type: 'text', text: 'コードの語' }] },
    );
    expect(findMatches(doc, 'の語').length).toBe(4);
  });

});

describe('findMatches の境界', () => {
  test('ブロックをまたぐ一致は作らない', () => {
    const doc = docOf(para('りんご'), para('みかん'));
    expect(findMatches(doc, 'りんごみかん')).toEqual([]);
  });

  test('書式で分かれたテキストをまたいで一致する', () => {
    const doc = docOf({
      type: 'paragraph',
      content: [
        { type: 'text', text: '検索' },
        { type: 'text', marks: [{ type: 'bold' }], text: '語' },
        { type: 'text', text: 'です' },
      ],
    });
    const matches = findMatches(doc, '検索語');
    expect(matches.length).toBe(1);
    expect(textAt(doc, matches[0].from, matches[0].to)).toBe('検索語');
  });

  test('画像の前後にあるテキストを別々に探す', () => {
    const doc = docOf(
      para('前'),
      { type: 'image', attrs: { src: 'a.png' } },
      para('後'),
    );
    expect(findMatches(doc, '前后')).toEqual([]);
    expect(findMatches(doc, '前').length).toBe(1);
    expect(findMatches(doc, '後').length).toBe(1);
  });

  test('正規表現の記号は文字として探す', () => {
    const doc = docOf(para('a.b と axb と (c) と [d]'));
    expect(findMatches(doc, 'a.b').length).toBe(1);
    expect(findMatches(doc, '(c)').length).toBe(1);
    expect(findMatches(doc, '[d]').length).toBe(1);
    expect(findMatches(doc, '\\').length).toBe(0);
  });

  test('空の検索語では何も返さない', () => {
    expect(findMatches(docOf(para('テスト')), '')).toEqual([]);
  });

  test('重なる一致は前から順に、重ならないように返す', () => {
    const doc = docOf(para('aaaa'));
    expect(findMatches(doc, 'aa').length).toBe(2);
  });
});

describe('stepMatch', () => {
  test('次へ進み、端を越えたら先頭へ回る', () => {
    expect(stepMatch(0, 3, 1)).toBe(1);
    expect(stepMatch(2, 3, 1)).toBe(0);
  });
  test('前へ戻り、先頭より前は末尾へ回る', () => {
    expect(stepMatch(0, 3, -1)).toBe(2);
    expect(stepMatch(1, 3, -1)).toBe(0);
  });
  test('一致が無ければ -1', () => {
    expect(stepMatch(0, 0, 1)).toBe(-1);
  });
});
