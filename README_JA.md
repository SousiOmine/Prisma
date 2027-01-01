# Prisma

Windows、macOS、Linux、Androidで使えるメモアプリです。[English](README.md)

![Prismaのデスクトップ画面](docs/screenshots/desktop-light.png)

<p align="center">
  <img src="docs/screenshots/narrow-list.png" width="250" alt="狭いウィンドウでのメモ一覧">
  <img src="docs/screenshots/narrow-editor.png" width="250" alt="狭いウィンドウでのエディタ">
</p>

<p align="center"><img src="docs/screenshots/desktop-dark.png" width="720" alt="ダークテーマのPrisma"></p>

## インストール

[Releases](https://github.com/SousiOmine/Prisma/releases/latest)から環境に合うファイルをダウンロードします。

- Windows: `prisma_windows_amd64_installer.exe`を実行します。
- macOS: Apple siliconは`prisma_darwin_arm64.dmg`、Intelは`prisma_darwin_amd64.dmg`を開き、PrismaをApplicationsへドラッグします。macOS 12以降が必要です。
- Linux: `prisma_linux_amd64.deb`か`prisma_linux_amd64.rpm`をインストールするか、`prisma_linux_amd64.AppImage`を実行します。GTK 3とWebKit2GTK 4.1が必要です。
- Android: `prisma_android_universal.apk`をインストールします。Android 11以降でフォルダを開くには「すべてのファイルへのアクセス」を許可します。Android 5.0以降が必要です。

リリースビルドは公証を受けていないため、初回起動時にWindowsやmacOSで警告が出ることがあります。

端末間で同期するには、ライブラリのフォルダをSyncthingやMEGAなどのフォルダ同期ソフトに置きます。

## コマンドラインツール

LinuxとmacOS:

```sh
curl -fsSL https://github.com/SousiOmine/Prisma/releases/latest/download/install.sh | sh
```

Windowsでは`prisma_cli_windows_amd64.zip`をダウンロードします。使い方は`prisma --help`で確認できます。

## ブラウザ拡張

ChromeとFirefox向けの拡張は`extension/`にあります。

```sh
cd extension
bun install
bun run build
```

Chromeは`chrome://extensions`から`extension/dist/chrome`を、Firefoxは`about:debugging`から`extension/dist/firefox/manifest.json`を読み込みます。初回はポップアップの`Prismaと接続`を押し、Prisma側で許可します。

Firefox用のXPIは各リリースに`prisma-webclip-firefox-<バージョン>.xpi`として含まれます。リリースのXPIはaddons.mozilla.orgで署名済みなので、通常のFirefoxにそのままインストールできます。自分でビルドしたXPIは未署名なので、`about:debugging`から一時アドオンとして読み込むか、`xpinstall.signatures.required`を`false`にしたFirefox ESR・Developer Edition・Nightlyにインストールします。

ビルド方法は[AGENTS.md](AGENTS.md)にあります。

## ライセンス

MITライセンスです。[LICENSE](LICENSE)を参照してください。
