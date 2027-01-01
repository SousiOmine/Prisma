# AGENTS.md — Prisma

Prisma は「思いついたことを、すぐに書き留める」ためのメモアプリ。このファイルには設計と開発の基本の決まりだけを書く。進捗、実装状態、予定は書かない。README など他の文書はユーザーが求めるまで作らない。

## 基本

- 最優先は即時入力。起動から書き始めるまでの手数を増やさない。
- リッチテキストは UpNote 程度の操作感と範囲。記法は見せず、ツールバーとショートカットで装飾する。ブロック編集と Word 並みのレイアウトは採用しない。
- メモはローカルフォルダの HTML ファイルが原本。端末間の同期は Syncthing などの外部ソフトに任せる。
- SQLite の索引は端末固有で同期しない。壊れたらファイルから作り直す。
- 独自の暗号化とロックは持たない。アクセス制御は OS に任せる。
- 見た目は Apple のメモ風。白基調で赤系アクセント `#d64050` を控えめに使う。色・文字サイズ・角丸は `frontend/src/app.css` のトークンだけを使い、直書きしない。PC は 3 ペインでタブを持たない。窓が狭いときは1ペイン表示に切り替える。
- 画面の文字は日本語。設定などの説明文は基本置かず、操作で何が変わるかの説明が要るときだけ短く1行書く。
- やらないこと: ブロック編集、Markdown 記法の露出、Word 並みのレイアウト、独自の暗号化とロック、組み込みのクラウド同期、同期する SQLite 索引、専用検索エンジンと ORM、初期版での過去版保存。

## 技術

Wails v3 + Go。フロントは Svelte 5 Runes + TypeScript strict + Vite + Bun。エディタは Tiptap v3 + ProseMirror。UI は Vanilla CSS + CSS Custom Properties、Bits UI、Lucide。索引は modernc.org/sqlite + database/sql を直接使い、ORM は使わない。検索は Go で自作する。ファイル監視は fsnotify を使う。

## データの決まり

- 1 メモは 1 つの HTML ファイル `<uuidv7>.html`。タイトルは `<title>` だけに持ち、ファイル名と分離する。meta は `prisma:id`、`prisma:created`、`prisma:updated`、`prisma:tag`、`prisma:source`、`prisma:trashed-from`。本文は `<body>` 内の HTML をそのまま保存する。
- ライブラリは `.prisma/library.json` のあるフォルダ。サブフォルダがノートブックで `.notebook.json` を持つ。フォルダ名が表示名。1 メモの所属は 0〜1。
- ゴミ箱は `.prisma/trash/`。添付は `.prisma/attachments/<sha256>.<ext>` に内容ハッシュで一元管理。メモ間リンクは同一ライブラリ内の UUID 参照とバックリンク。
- 同じ ID のメモが複数あれば上書きせず両方残す。書き込みは一時ファイルを作ってから rename する。
- 表示中のライブラリのフォルダを fsnotify で再帰的に監視し、外部の変更は索引を更新して `prisma:library-changed` で画面へ知らせる。手動の再読み込みボタンは置かない。
- 置き場所の詳細は `internal/device` と `internal/store` のコードを正とする。

## 配布と更新

- 配布は GitHub Releases。`v<version>` タグを push すると `.github/workflows/release.yml` が OS 別の成果物と `SHA256SUMS` を作って公開する。バージョンは `version.txt` を正とする。
- インストーラーは Windows が NSIS、macOS が DMG、Linux が AppImage・deb・rpm。Linux は `-tags gtk3` でビルドする。
- アプリ内更新は Wails の `pkg/updater` と GitHub provider。起動後と 6 時間ごとに確認し、見つかればダウンロードと検証まで行う。適用は利用者の確認後。Android ではリリースページをブラウザで開くだけにする。
- 自動更新が読むアーカイブは `prisma_<platform>_<arch>.zip` か `.tar.gz` で、中身はトップレベルに実行ファイル 1 つ。名前は `updater.go` の `updaterAssetName` が選ぶ。
- Android の APK は固定のリリースキーストアで署名する。キーストアは GitHub Secrets（`ANDROID_KEYSTORE_BASE64` ほか）に置く。別の鍵で署名すると上書きインストールできない。アプリ ID は `com.sousiomine.prisma`、versionCode はタグから `major*1000000 + minor*1000 + patch` で計算する。

## ブラウザ拡張

- `extension/` は Chrome と Firefox の Manifest V3 拡張。同じ TypeScript から `bun run build` で `dist/chrome` と `dist/firefox` を作る。権限は `activeTab`、`scripting`、`storage`、`contextMenus`、`alarms` と `http://127.0.0.1/*` だけにする。
- 拡張は表示中のページから URL・タイトル・本文 HTML を取り、`127.0.0.1` のブリッジへ POST する。アプリ側は `internal/core/webclip_extract.go` の `extractClipPage` でメモにし、画像を添付に保存する。
- ブリッジは `internal/bridge`。`127.0.0.1` の 47823〜47832 番を順に試し、`/v1/ping` 以外は初回ペアリングのトークンを `Authorization: Bearer` に要求する。Web ページ由来の `Origin` は拒否する。
- 保存先は端末設定 `webClip`。未設定なら最初のライブラリのルートに `Webクリップ` ノートブックを作って保存する。Android の共有メニューからの保存も同じ保存先へ入る。
- デスクトップ版はウィンドウを閉じても隠してトレイに常駐する。二重起動では既存のウィンドウを開く。終了はトレイの「終了」か設定画面の「Prismaを終了」から行う。
- ログイン時の自動起動は初期値で有効。設定画面の「起動」で切り替える。
- 拡張を変えたら `cd extension && bun run check && bun run build` も通す。

## CLI

- `cmd/prisma` が単体の `prisma` コマンド。Wails を起動せず `internal/core` を直接使い、アプリと同じライブラリフォルダ・端末設定・索引を共有する。
- 出力は既定が整形テキスト。`--json` で `{"ok":true,"data":…}` か `{"ok":false,"error":{"code":…}}` を返す。終了コードは 0 成功、1 入力・内容エラー、2 見つからない・曖昧、3 I/O・内部エラー。
- メモ本文を書き換えるコマンドは持たない。`memo path` と `memo create` が絶対パスを返し、利用者は HTML ファイルを直接編集する。`memo touch` が更新、`memo check` が検査、`memo get` と `memo search` は本文を Markdown で返す。
- 対象は ID のほか、一意な名前・タイトル・パスと 8 文字以上の ID 接頭辞。複数一致したら推測せず候補を返す。
- `prisma update` は CLI 自身を更新する。`--check` は確認だけ。`install.sh` がインストーラーで、リリース資産に含める。

## 構成と約束

- `main.go` が Wails の起動。`appservice.go` の `AppService` が唯一の Wails サービスで、公開メソッドがバインディングになる。
- ロジックは `internal/`、画面は `frontend/src/`。`frontend/bindings/` は生成物なので触らない。状態は `frontend/src/lib/` の小さなモジュールが持ち、子は props とコールバックだけを受け取る。
- Go は標準スタイルでエラーは日本語。SQL は `internal/store` 以外から触らない。TypeScript は strict、Svelte 5 の runes、CSS はトークンだけを使う。
- 変更したら `go test ./internal/...`、`go test -tags gtk3 .`、`cd frontend && bun run check && bun run test`、`wails3 build EXTRA_TAGS=gtk3` を通す。画面の変更は起動して確認する。
- コミット前に `jevlint hook --staged` を通す。止まったら関数やファイルを分けてからコミットする。コミットは Conventional Commits 風の接頭辞と日本語の要約。
- バインディング再生成は `wails3 generate bindings -ts -i -clean=true -f "-tags gtk3"`。環境変数は `PRISMA_CONFIG_DIR`、`PRISMA_DATA_DIR`、`PRISMA_LIBRARY_DIR`、`PRISMA_UPDATE_API_BASE`。
- Android は `wails3 task android:build` でデバッグビルド、`wails3 task android:package:fat` で release APK を `bin/prisma.apk` に作る。ANDROID_HOME、NDK、JDK 17 以上が要る。戻る操作は `OnBackPressedDispatcher` で受け、`onBackPressed()` のオーバーライドは使わない。
