import {
  captureTab,
  ext,
  findServer,
  flushQueue,
  getQueue,
  savePayload,
  setBadge,
  syncBadge,
} from './shared';

const bx = ext();
const MENU_ID = 'prisma-save-page';
const ALARM = 'prisma-flush-queue';

function setup() {
  try {
    bx.contextMenus.create({ id: MENU_ID, title: 'このページをPrismaに保存', contexts: ['page'] });
  } catch {
    // Already created (browser start after install).
  }
  try {
    bx.alarms.create(ALARM, { periodInMinutes: 1 });
  } catch {
    // Alarms are best effort.
  }
}

bx.runtime.onInstalled.addListener(() => {
  setup();
});

bx.runtime.onStartup.addListener(() => {
  setup();
  void flushAndSync();
});

let badgeTimer: ReturnType<typeof setTimeout> | undefined;

async function flashBadge(text: string, color: string) {
  await setBadge(text, color);
  if (badgeTimer) clearTimeout(badgeTimer);
  badgeTimer = setTimeout(() => {
    void syncBadge();
  }, 2200);
}

async function flushAndSync() {
  try {
    await flushQueue();
  } catch {
    // Try again on the next alarm.
  }
  await syncBadge();
}

async function saveFromTab(tab?: any) {
  try {
    if (!tab || typeof tab.id !== 'number') {
      const tabs = await bx.tabs.query({ active: true, currentWindow: true });
      tab = tabs && tabs[0];
    }
    if (!tab || typeof tab.id !== 'number') return;
    const payload = await captureTab(tab.id, { url: tab.url, title: tab.title });
    if (!payload) {
      await flashBadge('×', '#c0392b');
      return;
    }
    const outcome = await savePayload(payload);
    if (outcome.ok) {
      await flashBadge('✓', '#2e7d32');
      return;
    }
    if (outcome.reason === 'queued') {
      const queue = await getQueue();
      await setBadge(String(queue.length), '#c77700');
      return;
    }
    await flashBadge('!', '#c0392b');
  } catch {
    await flashBadge('!', '#c0392b');
  }
}

bx.contextMenus.onClicked.addListener((info: any, tab?: any) => {
  if (info && info.menuItemId === MENU_ID) void saveFromTab(tab);
});

bx.commands.onCommand.addListener((command: string, tab?: any) => {
  if (command === 'save-page') void saveFromTab(tab);
});

bx.alarms.onAlarm.addListener((alarm: any) => {
  if (alarm && alarm.name === ALARM) void flushAndSync();
});
