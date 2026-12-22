// 画面下に出すトーストの文言・操作ボタン・自動で消えるタイマーをまとめる。
// マウスやフォーカスが乗っている間はタイマーを止め、離れたら残り時間で再開する。

export type ToastAction = { label: string; run: () => Promise<void> | void };

const ACTION_MS = 6000;
const PLAIN_MS = 3600;
const RESUME_MIN_MS = 1500;

export function createToast() {
  let message = $state('');
  let action = $state.raw<ToastAction | null>(null);
  let busy = $state(false);
  let timer: ReturnType<typeof setTimeout> | undefined;
  let deadline = 0;
  let paused = false;

  function hide() {
    message = '';
    action = null;
    busy = false;
    paused = false;
  }

  function schedule(ms: number) {
    clearTimeout(timer);
    deadline = Date.now() + ms;
    timer = setTimeout(hide, ms);
  }

  function show(msg: string, next?: ToastAction) {
    clearTimeout(timer);
    message = msg;
    action = next ?? null;
    busy = false;
    paused = false;
    schedule(next ? ACTION_MS : PLAIN_MS);
  }

  function clear() {
    clearTimeout(timer);
    hide();
  }

  // 画面が外れるときに、残っている自動消去のタイマーを止める。
  function dispose() {
    clearTimeout(timer);
    timer = undefined;
    paused = false;
  }

  function pause() {
    if (!message || paused || busy) return;
    paused = true;
    clearTimeout(timer);
    deadline = Math.max(0, deadline - Date.now());
  }

  function resume() {
    if (!message || !paused || busy) return;
    paused = false;
    schedule(Math.max(RESUME_MIN_MS, deadline));
  }

  async function runAction() {
    const current = action;
    if (!current || busy) return;
    busy = true;
    paused = false;
    clearTimeout(timer);
    try {
      await current.run();
    } finally {
      if (action === current) {
        busy = false;
        schedule(PLAIN_MS);
      }
    }
  }

  return {
    get message() {
      return message;
    },
    get action() {
      return action;
    },
    get busy() {
      return busy;
    },
    show,
    clear,
    dispose,
    pause,
    resume,
    runAction,
  };
}
