// メモのタグの状態と保存。表示を先に更新し、SetMemoTags は順番に送る。
// 入力欄と候補の表示は TagRow.svelte が受け持つ。

import { AppService } from '../../bindings/github.com/SousiOmine/Prisma';
import type { MemoDetail } from '../../bindings/github.com/SousiOmine/Prisma/internal/core/models';
import { errorMessage } from './format';
import { MAX_MEMO_TAGS, cleanTags, splitTagInput, tagNameError, tagSuggestions } from './tags';

export interface MemoTagsDeps {
  getLibraryId: () => string;
  getCurrentId: () => string;
  /** ライブラリにあるタグ名。入力中の候補に使う。 */
  getTagOptions: () => string[];
  onError: (msg: string) => void;
  onTagsChanged?: (d: MemoDetail) => void;
  /** タグの保存でメモの更新日時が変わったとき。 */
  onUpdatedAt: (iso: string) => void;
}

export function createMemoTags(deps: MemoTagsDeps) {
  let tags = $state<string[]>([]);
  // 最後にサーバーが返したタグ。保存に失敗したときの戻り先。
  let serverTags: string[] = [];
  let editing = $state(false);
  let input = $state('');
  let active = $state(-1);
  let tagJobs: Array<{ id: string; lib: string; tags: string[] }> = [];
  let tagRunPromise: Promise<void> | null = null;

  const suggestions = $derived(editing ? tagSuggestions(deps.getTagOptions(), tags, input) : []);

  function sync(list: string[] | null | undefined) {
    const copy = [...(list ?? [])];
    tags = copy;
    serverTags = copy;
    editing = false;
    input = '';
    active = -1;
  }

  function startEditing() {
    input = '';
    active = -1;
    editing = true;
  }

  function closeEditing() {
    editing = false;
    input = '';
    active = -1;
  }

  // 手元の表示を先に更新し、保存は順番に送る。続けて複数の操作をしても
  // 前の変更が後の変更に上書きされない。
  function queue(next: string[]) {
    const id = deps.getCurrentId();
    const lib = deps.getLibraryId();
    tags = cleanTags(next);
    tagJobs.push({ id, lib, tags: tags.slice() });
    void runJobs();
  }

  function runJobs(): Promise<void> {
    if (tagRunPromise) return tagRunPromise;
    const run = (async () => {
      try {
        while (tagJobs.length > 0) {
          const job = tagJobs.shift()!;
          try {
            const d = await AppService.SetMemoTags(job.lib, job.id, job.tags);
            if (!d) continue;
            if (deps.getCurrentId() === job.id) {
              serverTags = [...(d.tags ?? [])];
              deps.onUpdatedAt(d.updatedAt);
              if (tagJobs.length === 0) tags = [...serverTags];
            }
            deps.onTagsChanged?.(d);
          } catch (err) {
            deps.onError(errorMessage(err));
            if (deps.getCurrentId() === job.id && tagJobs.length === 0) tags = [...serverTags];
          }
        }
      } finally {
        tagRunPromise = null;
      }
    })();
    tagRunPromise = run;
    return run;
  }

  function add(names: string[]) {
    const valid: string[] = [];
    for (const name of cleanTags(names)) {
      const problem = tagNameError(name);
      if (problem) {
        deps.onError(problem);
        continue;
      }
      valid.push(name);
    }
    if (valid.length === 0) return;
    const merged = cleanTags([...tags, ...valid]);
    if (merged.length === tags.length) return;
    if (merged.length > MAX_MEMO_TAGS) {
      deps.onError('タグが多すぎます（50個まで）');
      return;
    }
    queue(merged);
  }

  function remove(name: string) {
    if (!tags.includes(name)) return;
    queue(tags.filter((t) => t !== name));
  }

  function commitInput(keepOpen: boolean) {
    const names = cleanTags(splitTagInput(input));
    if (names.length > 0) add(names);
    input = '';
    active = -1;
    if (!keepOpen) editing = false;
  }

  function pickSuggestion(name: string) {
    add([name]);
    input = '';
    active = -1;
  }

  // 入力欄の文字が変わったら、候補の選択を先頭へ戻す。
  function setInput(value: string) {
    input = value;
    active = -1;
  }

  function onKeydown(e: KeyboardEvent) {
    if (e.isComposing || e.keyCode === 229) return;
    const list = suggestions;
    const idx = active >= 0 && active < list.length ? active : -1;
    if (e.key === 'ArrowDown') {
      if (list.length === 0) return;
      e.preventDefault();
      active = idx < 0 ? 0 : (idx + 1) % list.length;
    } else if (e.key === 'ArrowUp') {
      if (list.length === 0) return;
      e.preventDefault();
      active = idx < 0 ? list.length - 1 : (idx - 1 + list.length) % list.length;
    } else if (e.key === 'Enter') {
      e.preventDefault();
      if (idx >= 0) pickSuggestion(list[idx]);
      else if (input.trim() !== '') commitInput(true);
      else closeEditing();
    } else if (e.key === ',' || e.key === '、') {
      e.preventDefault();
      if (input.trim() !== '') commitInput(true);
    } else if (e.key === 'Backspace' && input === '' && tags.length > 0) {
      e.preventDefault();
      remove(tags[tags.length - 1]);
    } else if (e.key === 'Escape') {
      e.preventDefault();
      e.stopPropagation();
      closeEditing();
    }
  }

  function onBlur() {
    if (!editing) return;
    commitInput(false);
  }

  /** 送信中のタグの保存が終わるまで待つ。 */
  async function waitIdle(): Promise<void> {
    while (tagRunPromise) await tagRunPromise;
  }

  return {
    get tags() {
      return tags;
    },
    get editing() {
      return editing;
    },
    get input() {
      return input;
    },
    get active() {
      return active;
    },
    get suggestions() {
      return suggestions;
    },
    sync,
    startEditing,
    closeEditing,
    add,
    remove,
    commitInput,
    pickSuggestion,
    setInput,
    onKeydown,
    onBlur,
    waitIdle,
  };
}

export type MemoTags = ReturnType<typeof createMemoTags>;
