import { describe, expect, test } from 'bun:test';
import { cleanTags, sameTags, splitTagInput, tagNameError, tagSuggestions } from '../src/lib/tags';

describe('splitTagInput', () => {
  test('カンマで分ける', () => {
    expect(splitTagInput('仕事, 急ぎ、あとで ')).toEqual(['仕事', '急ぎ', 'あとで']);
    expect(splitTagInput('  ')).toEqual([]);
  });
});

describe('cleanTags', () => {
  test('空白と先頭の#を除いて重複を落とし、名前順に並べる', () => {
    expect(cleanTags([' #仕事 ', '仕事', '##', '', '急ぎ', '#急ぎ'])).toEqual(['仕事', '急ぎ']);
  });

  test('タグの中の#は残す', () => {
    expect(cleanTags(['C#'])).toEqual(['C#']);
  });
});

describe('tagSuggestions', () => {
  test('付いているタグを除き、入力に含まれるものを返す', () => {
    expect(tagSuggestions(['仕事', '急ぎ', '旅行'], ['仕事'], '')).toEqual(['急ぎ', '旅行']);
    expect(tagSuggestions(['仕事', '急ぎ', '旅行'], ['仕事'], '#急')).toEqual(['急ぎ']);
    expect(tagSuggestions(['API', 'api設計'], [], 'api')).toEqual(['API', 'api設計']);
  });

  test('候補は8件まで', () => {
    const many = Array.from({ length: 12 }, (_, i) => 'tag' + i);
    expect(tagSuggestions(many, [], '').length).toBe(8);
  });
});

describe('sameTags', () => {
  test('順序どおりに比べ、nullは空と同じ', () => {
    expect(sameTags(['a', 'b'], ['a', 'b'])).toBe(true);
    expect(sameTags(null, [])).toBe(true);
    expect(sameTags(['a', 'b'], ['b', 'a'])).toBe(false);
    expect(sameTags(['a'], ['a', 'b'])).toBe(false);
  });
});
describe('tagNameError', () => {
  test('長すぎる名前と制御文字を断る', () => {
    expect(tagNameError('あ'.repeat(50))).toBe('');
    expect(tagNameError('あ'.repeat(51))).toBe('タグが長すぎます（50文字まで）');
    expect(tagNameError('仕事\t急ぎ')).toBe('タグに使えない文字が含まれています');
    expect(tagNameError('仕事\n急ぎ')).toBe('タグに使えない文字が含まれています');
    expect(tagNameError('仕事\ufffd急ぎ')).toBe('タグに使えない文字が含まれています');
    expect(tagNameError('C#')).toBe('');
  });
});
