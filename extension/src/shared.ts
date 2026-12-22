// Shared helpers for the popup and the background worker. Everything that
// talks to Prisma lives here so Chrome and Firefox send identical requests.

export const SERVICE = 'prisma-webclip';
export const API_VERSION = 1;
export const FIRST_PORT = 47823;
export const PORT_COUNT = 10;
export const PORTS: number[] = Array.from({ length: PORT_COUNT }, (_, i) => FIRST_PORT + i);
// Keep one queued clip well under the storage quota of both browsers.
export const MAX_HTML_CHARS = 900_000;
export const MAX_QUEUE = 3;

export type ClipPayload = {
  url: string;
  title: string;
  html: string;
  capturedAt: string;
};

export type Destination = {
  libraryId: string;
  libraryName: string;
  notebookId: string;
  notebookName: string;
  isDefault: boolean;
};

export type QueueItem = {
  payload: ClipPayload;
  queuedAt: string;
};

export type ServerInfo = { port: number; version: string };

/** Browser extension API namespace: browser.* on Firefox, chrome.* on Chrome. */
export function ext(): any {
  return (globalThis as any).browser ?? (globalThis as any).chrome;
}

export function isFirefox(): boolean {
  try {
    return String(ext().runtime.getURL('')).startsWith('moz-extension://');
  } catch {
    return false;
  }
}

export async function storageGet<T>(keys: string[]): Promise<Partial<T>> {
  return (await ext().storage.local.get(keys)) as Partial<T>;
}

export async function storageSet(values: Record<string, unknown>): Promise<void> {
  await ext().storage.local.set(values);
}

export async function storageRemove(keys: string[]): Promise<void> {
  await ext().storage.local.remove(keys);
}

/** A random 256-bit hex token the popup generates once per browser profile. */
export function newToken(): string {
  const bytes = new Uint8Array(32);
  crypto.getRandomValues(bytes);
  return Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('');
}

export async function pingPort(port: number, timeoutMs = 700): Promise<ServerInfo | null> {
  try {
    const res = await fetch(`http://127.0.0.1:${port}/v1/ping`, {
      cache: 'no-store',
      signal: AbortSignal.timeout(timeoutMs),
    });
    if (!res.ok) return null;
    const data = await res.json();
    if (data && data.service === SERVICE) {
      return { port, version: String(data.version ?? '') };
    }
  } catch {
    // Nothing listens here.
  }
  return null;
}

/** Resolves with the first port that answers as the Prisma bridge. */
function firstAnswer(ports: number[]): Promise<ServerInfo | null> {
  return new Promise((resolve) => {
    let pending = ports.length;
    if (pending === 0) {
      resolve(null);
      return;
    }
    for (const port of ports) {
      void pingPort(port).then((info) => {
        if (info) resolve(info);
        else if (--pending === 0) resolve(null);
      });
    }
  });
}

/**
 * Finds the app's bridge on the loopback port range. The port saved last
 * time is asked first and alone, because a closed loopback port can take a
 * while to refuse the connection on some systems. Only when that port does
 * not answer are the other ports probed, and the first answer wins.
 */
export async function findServer(cachedPort?: number): Promise<ServerInfo | null> {
  const known = cachedPort && PORTS.includes(cachedPort) ? cachedPort : 0;
  if (known) {
    // 応答するアプリなら往復は数ミリ秒で終わる。返らないポートを長く
    // 待つと、アプリが止まっているときの待ち時間がそのまま増える。
    const hit = await pingPort(known, 400);
    if (hit) return hit;
  }
  return firstAnswer(PORTS.filter((p) => p !== known));
}

export type ApiResult = { ok: boolean; status: number; data: any; error?: string };

export async function api(
  port: number,
  path: string,
  token: string | null,
  init?: { method?: string; body?: unknown },
): Promise<ApiResult> {
  const headers: Record<string, string> = {};
  if (token) headers['Authorization'] = `Bearer ${token}`;
  if (init && init.body !== undefined) headers['Content-Type'] = 'application/json';
  try {
    const res = await fetch(`http://127.0.0.1:${port}${path}`, {
      method: init?.method ?? 'GET',
      headers,
      body: init && init.body !== undefined ? JSON.stringify(init.body) : undefined,
      cache: 'no-store',
    });
    let data: any = null;
    try {
      data = await res.json();
    } catch {
      data = null;
    }
    return { ok: res.ok, status: res.status, data, error: data?.error };
  } catch {
    return { ok: false, status: 0, data: null, error: 'Prismaに接続できません' };
  }
}

/**
 * Runs inside the page (serialized by scripting.executeScript), so it must be
 * self-contained. It strips scripts and styles from a copy of the document
 * and hands the rendered HTML to Prisma, which extracts the article.
 */
export function extractPage(): ClipPayload {
  const capturedAt = new Date().toISOString();
  const url = location.href;
  const title = document.title || '';
  try {
    const doc = document.cloneNode(true) as Document;
    doc.querySelectorAll('script, style, noscript, template, svg, canvas, iframe').forEach((n) => n.remove());
    let html = '<!doctype html>\n' + (doc.documentElement ? doc.documentElement.outerHTML : '');
    // The same cap as MAX_HTML_CHARS. Kept literal because this function is
    // serialized without its closure.
    if (html.length > 900000) html = html.slice(0, 900000);
    return { url, title, html, capturedAt };
  } catch {
    return { url, title, html: '', capturedAt };
  }
}

/**
 * Captures the page in tabId. Pages the browser does not let extensions read
 * (the PDF viewer, internal pages) fall back to a link-only clip when the URL
 * is http(s).
 */
export async function captureTab(
  tabId: number,
  fallback: { url?: string; title?: string },
): Promise<ClipPayload | null> {
  const url = fallback.url ?? '';
  if (!/^https?:\/\//i.test(url)) return null;
  try {
    const results = await ext().scripting.executeScript({ target: { tabId }, func: extractPage });
    const result = results && results[0] && results[0].result;
    if (result && typeof result.url === 'string' && result.url) {
      return result as ClipPayload;
    }
  } catch {
    // Fall through to the link-only clip.
  }
  return { url, title: fallback.title ?? '', html: '', capturedAt: new Date().toISOString() };
}

export async function getQueue(): Promise<QueueItem[]> {
  const st = await storageGet<{ queue: QueueItem[] }>(['queue']);
  return Array.isArray(st.queue) ? st.queue : [];
}

export async function enqueueClip(payload: ClipPayload): Promise<{ ok: boolean; count: number }> {
  const queue = await getQueue();
  if (queue.length >= MAX_QUEUE) return { ok: false, count: queue.length };
  queue.push({ payload, queuedAt: new Date().toISOString() });
  await storageSet({ queue });
  return { ok: true, count: queue.length };
}

export async function setBadge(text: string, color?: string): Promise<void> {
  try {
    const action = ext().action;
    await action.setBadgeText({ text });
    if (text && color) await action.setBadgeBackgroundColor({ color });
  } catch {
    // The toolbar button may be unavailable while the browser starts.
  }
}

/** Shows the number of queued clips, or clears the badge when none remain. */
export async function syncBadge(): Promise<void> {
  const queue = await getQueue();
  if (queue.length > 0) await setBadge(String(queue.length), '#c77700');
  else await setBadge('');
}

export type FlushResult = { sent: number; remaining: number; connected: boolean };

/** Sends clips that were queued while Prisma was not running. */
export async function flushQueue(port?: number): Promise<FlushResult> {
  let queue = await getQueue();
  if (queue.length === 0) return { sent: 0, remaining: 0, connected: true };
  const st = await storageGet<{ token?: string; port?: number }>(['token', 'port']);
  if (!st.token) return { sent: 0, remaining: queue.length, connected: false };
  const server = await findServer(port ?? st.port);
  if (!server) return { sent: 0, remaining: queue.length, connected: false };
  await storageSet({ port: server.port });

  let sent = 0;
  while (queue.length > 0) {
    const item = queue[0];
    const res = await api(server.port, '/v1/clips', st.token, {
      method: 'POST',
      body: { version: API_VERSION, ...item.payload },
    });
    if (!res.ok) break;
    sent += 1;
    queue = queue.slice(1);
    await storageSet({ queue });
  }
  return { sent, remaining: queue.length, connected: true };
}

export type SaveOutcome =
  | { ok: true; notebookName?: string }
  | { ok: false; reason: 'queued' | 'queued-full' | 'not-paired' | 'unauthorized' | 'error'; message?: string };

/** Sends one clip to Prisma, or queues it when the app is not reachable. */
export async function savePayload(payload: ClipPayload): Promise<SaveOutcome> {
  const st = await storageGet<{ token?: string; port?: number }>(['token', 'port']);
  if (!st.token) return { ok: false, reason: 'not-paired' };
  const server = await findServer(st.port);
  if (!server) {
    const q = await enqueueClip(payload);
    if (!q.ok) return { ok: false, reason: 'queued-full', message: `保存待ちがいっぱいです（${q.count}件）` };
    return { ok: false, reason: 'queued' };
  }
  await storageSet({ port: server.port });
  const res = await api(server.port, '/v1/clips', st.token, {
    method: 'POST',
    body: { version: API_VERSION, ...payload },
  });
  if (res.ok) return { ok: true, notebookName: res.data?.notebookName };
  if (res.status === 401) return { ok: false, reason: 'unauthorized', message: res.error };
  if (res.status === 0) {
    const q = await enqueueClip(payload);
    if (!q.ok) return { ok: false, reason: 'queued-full', message: `保存待ちがいっぱいです（${q.count}件）` };
    return { ok: false, reason: 'queued' };
  }
  return { ok: false, reason: 'error', message: res.error ?? '保存できませんでした' };
}

export function destinationText(d: Destination): string {
  if (!d) return '';
  const parts = [d.libraryName, d.notebookName].filter((s) => !!s);
  return `保存先: ${parts.join(' / ')}`;
}
