import {
  api,
  captureTab,
  destinationText,
  ext,
  findServer,
  flushQueue,
  getQueue,
  isFirefox,
  newToken,
  savePayload,
  setBadge,
  storageGet,
  storageSet,
  syncBadge,
  type Destination,
} from './shared';

const bx = ext();
const LOCAL_ORIGIN = 'http://127.0.0.1/*';

function el<T extends HTMLElement>(id: string): T {
  return document.getElementById(id) as T;
}

type TabInfo = { id?: number; url?: string; title?: string };
type View = 'loading' | 'connect' | 'save' | 'done';

let tab: TabInfo | null = null;
let server: { port: number; version: string } | null = null;
let token = '';
let destination: Destination | null = null;
let busy = false;

function show(view: View) {
  for (const v of ['loading', 'connect', 'save', 'done'] as View[]) {
    el('view-' + v).hidden = v !== view;
  }
}

function setNote(id: 'connect-note' | 'save-note', text: string) {
  const node = el<HTMLParagraphElement>(id);
  node.textContent = text;
  node.hidden = !text;
}

async function updateQueuedPill() {
  const queue = await getQueue();
  const pill = el('queued-pill');
  pill.hidden = queue.length === 0;
  pill.textContent = `保存待ち ${queue.length}件`;
}

function showConnect(note: string, label?: string) {
  show('connect');
  const btn = el<HTMLButtonElement>('connect-btn');
  btn.hidden = false;
  btn.disabled = false;
  btn.textContent = label ?? (token ? '接続を確認' : 'Prismaと接続');
  setNote('connect-note', note);
  void updateQueuedPill();
}

async function requestLocalhostPermission(): Promise<boolean> {
  try {
    const perms = bx.permissions;
    if (!perms) return true;
    const has = await perms.contains({ origins: [LOCAL_ORIGIN] });
    if (has) return true;
    const granted = await perms.request({ origins: [LOCAL_ORIGIN] });
    return granted !== false;
  } catch {
    // Chrome grants manifest host permissions at install and cannot ask at
    // runtime; the fetch that follows is the real check there.
    return !isFirefox();
  }
}

async function flushQueued() {
  try {
    const result = await flushQueue(server ? server.port : undefined);
    if (result.sent > 0) {
      setNote('save-note', `保存待ちだった${result.sent}件を保存しました。`);
    }
  } catch {
    // Keep the queue for the next attempt.
  }
  await updateQueuedPill();
  await syncBadge();
}

async function enterSaveView(port: number) {
  const status = await api(port, '/v1/status', token);
  if (!status.ok) {
    setNote('connect-note', status.error ?? '接続を確認できませんでした。');
    return;
  }
  destination = status.data.destination as Destination;
  el('save-dest').textContent = destinationText(destination);
  show('save');
  await updateQueuedPill();
  await flushQueued();
}

async function init() {
  const requestedTab = Number(new URLSearchParams(location.search).get('tabId'));
  if (Number.isInteger(requestedTab) && requestedTab > 0) {
    // Opened outside the toolbar popup, for tests or bookmarks: work on that tab.
    try {
      tab = await bx.tabs.get(requestedTab);
    } catch {
      tab = null;
    }
  } else {
    try {
      const tabs = await bx.tabs.query({ active: true, currentWindow: true });
      tab = (tabs && tabs[0]) || null;
    } catch {
      tab = null;
    }
  }
  const url = tab?.url ?? '';
  const title = tab?.title ?? '';
  el('connect-page').textContent = title || url;
  el('save-page').textContent = title || url;

  if (!/^https?:\/\//i.test(url)) {
    showConnect('このページは保存できません。Webページを開いてから使ってください。', '');
    el<HTMLButtonElement>('connect-btn').hidden = true;
    return;
  }

  const st = await storageGet<{ token?: string; port?: number }>(['token', 'port']);
  token = st.token ?? '';
  server = await findServer(st.port);
  if (server) await storageSet({ port: server.port });

  if (!server) {
    if (token) {
      show('save');
      el('save-dest').textContent = '';
      el<HTMLButtonElement>('save-btn').textContent = '保存待ちにする';
      setNote('save-note', 'Prismaが起動していません。保存は「保存待ち」に入り、Prismaを起動すると自動で保存されます。');
      await updateQueuedPill();
      return;
    }
    showConnect('Prismaを起動してから「Prismaと接続」を押してください。');
    return;
  }

  if (!token) {
    showConnect('');
    return;
  }

  const status = await api(server.port, '/v1/status', token);
  if (status.ok) {
    destination = status.data.destination as Destination;
    el('save-dest').textContent = destinationText(destination);
    show('save');
    await updateQueuedPill();
    await flushQueued();
    return;
  }
  if (status.status === 401) {
    showConnect('Prismaとの接続を確認します。「接続を確認」を押してください。');
    return;
  }
  showConnect(status.error ?? 'Prismaに接続できませんでした。');
}

async function onConnect() {
  if (busy) return;
  busy = true;
  const btn = el<HTMLButtonElement>('connect-btn');
  btn.disabled = true;
  try {
    const permitted = await requestLocalhostPermission();
    if (!permitted) {
      setNote('connect-note', 'ブラウザの拡張機能の設定から、127.0.0.1 へのアクセスを許可してください。');
      return;
    }
    const found = await findServer();
    if (!found) {
      setNote('connect-note', 'Prismaを起動してから、もう一度押してください。');
      return;
    }
    server = found;
    await storageSet({ port: found.port });
    if (!token) {
      token = newToken();
      await storageSet({ token });
    }

    const status = await api(found.port, '/v1/status', token);
    if (status.ok) {
      await enterSaveView(found.port);
      return;
    }
    if (status.status !== 401) {
      setNote('connect-note', status.error ?? 'Prismaに接続できませんでした。');
      return;
    }

    const pair = await api(found.port, '/v1/pair', null, {
      method: 'POST',
      body: { token, client: isFirefox() ? 'Firefox' : 'Chrome' },
    });
    if (!pair.ok) {
      setNote('connect-note', pair.error ?? '接続を要求できませんでした。');
      return;
    }
    if (pair.data && pair.data.status === 'connected') {
      await enterSaveView(found.port);
      return;
    }
    btn.textContent = '接続を確認';
    setNote('connect-note', 'Prismaの画面で「許可」を押してください。許可されたら、もう一度このアイコンを押すと保存できます。');
  } catch {
    setNote('connect-note', '接続できませんでした。Prismaを起動してから、もう一度押してください。');
  } finally {
    busy = false;
    btn.disabled = false;
  }
}

async function onSave() {
  if (busy || !tab) return;
  busy = true;
  const btn = el<HTMLButtonElement>('save-btn');
  const original = btn.textContent ?? '';
  btn.disabled = true;
  btn.textContent = '保存しています…';
  try {
    const payload = await captureTab(Number(tab.id), { url: tab.url, title: tab.title });
    if (!payload) {
      setNote('save-note', 'このページは保存できません。');
      return;
    }
    const outcome = await savePayload(payload);
    if (outcome.ok) {
      el('done-dest').textContent = outcome.notebookName ? `${outcome.notebookName}に保存しました` : '';
      show('done');
      await setBadge('✓', '#2e7d32');
      setTimeout(() => {
        void syncBadge();
      }, 2000);
      setTimeout(() => window.close(), 700);
      return;
    }
    if (outcome.reason === 'queued') {
      setNote('save-note', 'Prismaが起動していないため、保存待ちにしました。Prismaを起動すると自動で保存されます。');
      await updateQueuedPill();
      const queue = await getQueue();
      await setBadge(String(queue.length), '#c77700');
    } else if (outcome.reason === 'queued-full') {
      setNote('save-note', outcome.message ?? '保存待ちがいっぱいです。Prismaを起動してから保存してください。');
    } else if (outcome.reason === 'unauthorized' || outcome.reason === 'not-paired') {
      showConnect('Prismaの画面で接続を許可してから「接続を確認」を押してください。');
    } else {
      setNote('save-note', outcome.message ?? '保存できませんでした。');
    }
  } catch {
    setNote('save-note', '保存できませんでした。');
  } finally {
    busy = false;
    btn.disabled = false;
    btn.textContent = original;
  }
}

el('connect-btn').addEventListener('click', () => void onConnect());
el('save-btn').addEventListener('click', () => void onSave());
void init();
