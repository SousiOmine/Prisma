// Builds the same TypeScript sources into extension/dist/chrome and
// extension/dist/firefox. Run with: bun run build
import { cpSync, mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';

const root = import.meta.dir;
const out = join(root, 'dist');
const pkg = JSON.parse(readFileSync(join(root, 'package.json'), 'utf8')) as { version: string };

const base = {
  manifest_version: 3,
  name: 'Prisma ウェブクリップ',
  version: pkg.version,
  description: '閲覧中のページの本文と画像をPrismaに保存します。',
  icons: {
    16: 'icons/icon16.png',
    32: 'icons/icon32.png',
    48: 'icons/icon48.png',
    128: 'icons/icon128.png',
  },
  action: {
    default_title: 'Prismaに保存',
    default_popup: 'popup.html',
    default_icon: {
      16: 'icons/icon16.png',
      32: 'icons/icon32.png',
    },
  },
  permissions: ['activeTab', 'scripting', 'storage', 'contextMenus', 'alarms'],
  host_permissions: ['http://127.0.0.1/*'],
  commands: {
    'save-page': {
      suggested_key: { default: 'Alt+Shift+S' },
      description: 'このページをPrismaに保存',
    },
  },
};

const chromeManifest = {
  ...base,
  background: { service_worker: 'background.js' },
};

const firefoxManifest = {
  ...base,
  background: { scripts: ['background.js'] },
  browser_specific_settings: {
    gecko: {
      id: 'prisma-webclip@sousiomine.github.io',
      strict_min_version: '140.0',
      data_collection_permissions: { required: ['none'] },
    },
  },
};

async function buildTarget(target: 'chrome' | 'firefox') {
  const dir = join(out, target);
  rmSync(dir, { recursive: true, force: true });
  mkdirSync(join(dir, 'icons'), { recursive: true });

  const result = await Bun.build({
    entrypoints: [join(root, 'src', 'background.ts'), join(root, 'src', 'popup.ts')],
    outdir: dir,
    target: 'browser',
    format: 'iife',
    minify: false,
    sourcemap: 'none',
  });
  if (!result.success) {
    for (const log of result.logs) console.error(log);
    process.exit(1);
  }

  for (const file of ['popup.html', 'popup.css']) {
    cpSync(join(root, 'src', file), join(dir, file));
  }
  cpSync(join(root, 'icons'), join(dir, 'icons'), { recursive: true });
  writeFileSync(
    join(dir, 'manifest.json'),
    JSON.stringify(target === 'chrome' ? chromeManifest : firefoxManifest, null, 2) + '\n',
  );
}

await buildTarget('chrome');
await buildTarget('firefox');
console.log('built extension/dist/chrome and extension/dist/firefox');
