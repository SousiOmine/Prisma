# Prisma

A notes app for Windows, macOS, Linux and Android. The interface is in Japanese. [日本語](README_JA.md)

![Prisma desktop app](docs/screenshots/desktop-light.png)

<p align="center">
  <img src="docs/screenshots/narrow-list.png" width="250" alt="Note list in a narrow window">
  <img src="docs/screenshots/narrow-editor.png" width="250" alt="Editor in a narrow window">
</p>

<p align="center"><img src="docs/screenshots/desktop-dark.png" width="720" alt="Prisma in dark mode"></p>

## Install

Download the file for your platform from [Releases](https://github.com/SousiOmine/Prisma/releases/latest).

- Windows: run `prisma_windows_amd64_installer.exe`.
- macOS: open `prisma_darwin_arm64.dmg` for Apple silicon or `prisma_darwin_amd64.dmg` for Intel, then drag Prisma to Applications. macOS 12 or later is required.
- Linux: install `prisma_linux_amd64.deb` or `prisma_linux_amd64.rpm`, or run `prisma_linux_amd64.AppImage`. GTK 3 and WebKit2GTK 4.1 are required.
- Android: install `prisma_android_universal.apk`. On Android 11 and later, allow "All files access" to open folders. Android 5.0 or later is required.

The builds are not notarized, so Windows or macOS may show a warning on first launch.

To sync between devices, put your library folder in a folder sync tool such as Syncthing or MEGA.

## Command-line tool

Linux and macOS:

```sh
curl -fsSL https://github.com/SousiOmine/Prisma/releases/latest/download/install.sh | sh
```

Windows: download `prisma_cli_windows_amd64.zip` from Releases. Run `prisma --help` for the commands.

## Browser extension

The Chrome and Firefox extension is in `extension/`. Build it with:

```sh
cd extension
bun install
bun run build
```

In Chrome, load `extension/dist/chrome` from `chrome://extensions`. In Firefox, load `extension/dist/firefox/manifest.json` from `about:debugging`. On first use, click `Prismaと接続` in the popup and approve it in Prisma.

Each release includes the Firefox XPI as `prisma-webclip-firefox-<version>.xpi`. The released XPI is signed on addons.mozilla.org and installs in regular Firefox. An XPI you build yourself is unsigned: load it as a temporary add-on from `about:debugging`, or install it in Firefox ESR, Developer Edition or Nightly with `xpinstall.signatures.required` set to `false`.

Build instructions are in [AGENTS.md](AGENTS.md).

## License

MIT License. See [LICENSE](LICENSE).
