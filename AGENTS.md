# AGENTS.md — Prisma

Prisma は「思いついたことを、すぐに書き留める」ためのメモアプリ。このファイルには設計と開発の基本の決まりだけを書く。進捗、実装状態、予定は書かない。README など他の文書はユーザーが求めるまで作らない。

## 基本

- ライセンスは MIT。全文をリポジトリ直下の `LICENSE` に置き、リリース資産にも含める。
- 最優先は即時入力。起動から書き始めるまでの手数を増やさない。
- リッチテキストは UpNote 程度の操作感と範囲。記法は見せず、ツールバーとショートカットで装飾する。ブロック編集と Word 並みのレイアウトは採用しない。
- メモはローカルフォルダの HTML ファイルが原本。端末間の同期は Syncthing などの外部ソフトに任せる。
- PC では、メモ一覧の行をサイドバーのノートブックか「未分類」へドラッグ&ドロップすると移動できる。同じ場所へは移動しない。ごみ箱へドラッグ&ドロップするとゴミ箱へ移り、元に戻すの通知を出す。
- ノートブックは親子の階層でサイドバーに並び、子を持つものは左の矢印で折りたためる。折りたたんだ状態は端末に覚えておき、表示中のノートブックの親は開く。
- 本文中の http/https のリンクをクリックすると、デスクトップでは既定のブラウザ、Android ではシステムのブラウザで開く。
- 段落と見出しの字下げは `data-indent` 属性（1〜6）で持つ。Tab/Shift+Tabと書式ツールバーのインデント増減で編集し、空の字下げ行で Enter を押すか、行頭で Backspace を押すと1段ずつ解除する。リストの入れ子は従来どおり Tiptap のリスト操作で行う。
- エディタへの画像の添付は、貼り付け・ドラッグ&ドロップ・ツールバーの「画像を挿入」で行い、`.prisma/attachments` に保存してメモからの相対パスで本文に挿入する。設定画面の「エディタ」で、長辺 1920px に収まるよう縮小して変換する自動圧縮（既定）か、元の画質のままかを選ぶ。アニメーション GIF・APNG と WebP は変換しない。
- 画像は端（辺と角）をドラッグして大きさを変えられる。縦横の比は保ち、結果は `img` の `width` と `height` 属性に px の数値で保存する（`frontend/src/lib/imageResize.ts`）。
- タグはエディタのタイトルの下に置き、付いているタグと薄い文字の「タグを追加」だけを並べる。タグの表示はラベル形のアイコンを使わず、`#` を頭に付けたハッシュタグにする。入力中は既存のタグを候補に出し、Enter かカンマで確定、× か空欄での Backspace で外す。サイドバーの「タグ」からタグごとの一覧を開き、メモ一覧の行には先頭2つと残りの件数を出す。タグの変更は `SetMemoTags` でメモファイルを書き換え、`prisma:updated` を更新する。
- メモを開いているときは Ctrl+F / Cmd+F かヘッダーの検索ボタンでメモ内検索のバーを開く。一致は本文の中で強調し、現在の一致だけアクセント色で塗る。Enter で次、Shift+Enter で前、Esc で閉じる。検索語は本文を書き換えず、保存の対象にもならない。表のセル・リスト・コードブロックの中も探す（`frontend/src/lib/memoSearch.ts`）。
- 本文の行間は `line-height: 1.7`、段落・リスト・表などの下余白は `0.55em`。表の列幅は初回ドラッグ時に全列を現在の表示幅で `colwidth` に固定し、どの境界をドラッグしても左側の列だけが変わるようにする（`frontend/src/lib/tableResize.ts`）。初回ドラッグ後は表が px の固定幅になる。
- SQLite の索引は端末固有で同期しない。壊れたらファイルから作り直す。
- 独自の暗号化とロックは持たない。アクセス制御は OS に任せる。
- 見た目は Apple のメモ風。白基調で赤系アクセント `#d64050` を控えめに使う。色は `frontend/src/app.css` のトークンだけを使い、直書きしない。PC は 3 ペインでタブを持たない。窓が狭いときはサイドバー・一覧・エディタの1ペイン表示に切り替える。
- 余白とサイズは 8px の倍数（4px まで）を基本にし、文字サイズ・角丸・色は `app.css` のトークン（`--fs-*`、`--radius-*` など）を使う。補足の文字は 12px 以上にする。本文は 16px、3 段階の文字色（`--text`、`--text-secondary`、`--text-tertiary`）は白背景でコントラスト 4.5 以上を保つ。ダイアログのボタンは `app.css` の `.btn`（`btn-primary` は緑の決定、`btn-danger` は赤の削除、`btn-ghost`）を共通で使い、削除は赤、決定は緑にする。アイコンは Lucide の `strokeWidth` 1.9、サイズは 16・20・24px の3段階に揃える。`pointer: coarse` の端末では `--tap` を 48px にして押せる部品の高さをそろえ、サイドバー・検索・設定・ツールバー内の入力の文字を 16px、タグ行を 14px に上げ、一覧の行は高さ 64px 以上・左右余白 16px にする。狭い画面の書式ツールバーは 7 列にし、検索バーはヘッダーの次の行へ回す。ノートブックのツリーで折りたたみ矢印を置く行は、矢印の当たり判定の幅（`--tap`）ぶん字下げし、フォルダのアイコンに矢印を重ねない。
- スクロール領域は `scrollbar-gutter: stable` で余白を常に確保し、コードブロックは `overflow-x: scroll` にする。表は横スクロールバーを出さず（`scrollbar-width: none`）、列幅の変更で表が本文より広くなっても高さが変わらないようにする。スクロールバーの有無で内容の幅や高さが変わらないようにする。
- テーマ（ライト・ダーク・システム）とアクセント色は端末設定に保存し、選んだ色から CSS 変数を計算して `frontend/src/lib/appearance.ts` が `<html>` に反映する。
- 設定は2ペインのモーダル。左にカテゴリ、右に選んだカテゴリの項目だけを出す。狭い画面ではカテゴリ一覧と内容を1ペインずつ切り替える。`pointer: coarse` の端末では画面いっぱいの全画面で開く。項目の説明文は基本置かず、操作で何が変わるかの説明が要るときだけ短く1行書き、保存先や処理の仕組みは書かない。選択肢の文言は「〜する」とせず、短い名詞形にする。

## 技術

Wails v3 + Go。フロントは Svelte 5 Runes + TypeScript strict + Vite + Bun。エディタは Tiptap v3 + ProseMirror。UI は Vanilla CSS + CSS Custom Properties、Bits UI、Lucide。索引は modernc.org/sqlite + database/sql を直接使い、ORM は使わない。検索は Go で自作する。ファイル監視は fsnotify を使う。

## データの決まり

- 1 メモは 1 つの HTML ファイル。`<uuidv7>.html`。タイトルは `<title>` だけに持ち、ファイル名と分離する。
- meta は `prisma:id`、`prisma:created`、`prisma:updated`、`prisma:tag`。ウェブクリップには元 URL を `prisma:source` に入れる。ゴミ箱に移したメモは元の相対パスを `prisma:trashed-from` に持つ。本文は `<body>` 内の HTML をそのまま保存するタグは1つにつき `prisma:tag` を1行で書き、名前順に並べ、空のタグは書かない。タグ名に使える文字は改行と制御文字を除く50文字までで、1メモ50個まで。
- ライブラリは `.prisma/library.json` のあるフォルダ。サブフォルダがノートブックで `.notebook.json` を持つ。フォルダ名が表示名。1 メモの所属は 0〜1。
- ゴミ箱は `.prisma/trash/`。ノートブックを削除すると配下のメモはゴミ箱へ移る。メモ以外のファイルや隠しフォルダが含まれるときは、削除前に確認ダイアログで対象を挙げ、了承された場合だけそれらも削除する。ごみ箱から元に戻すと元のフォルダを作り直す。添付は `.prisma/attachments/<sha256>.<ext>` に内容ハッシュで一元管理。メモ間リンクは同一ライブラリ内の UUID 参照とバックリンク。
- 同じ ID のメモが複数あれば上書きせず両方残す。書き込みは一時ファイルを作ってから rename する。
- 表示中のライブラリのフォルダは fsnotify で再帰的に監視する。外部でファイルやノートブックが変わったら索引を更新し、`prisma:library-changed` イベントで画面へ知らせる。一覧とノートブックは自動で読み直し、開いているメモは未編集のときだけ読み直す。手動の再読み込みボタンは置かない。
- 置き場所の詳細は `internal/device` と `internal/store` のコードを正とする。

## 配布と更新

- 配布は GitHub Releases。`v<version>` タグを push すると `.github/workflows/release.yml` が OS 別の成果物と `SHA256SUMS` を作って公開する。バージョンは `version.txt` を正とし、ワークフローがタグから注入する。
- Firefox 拡張の XPI は `extension/pack_xpi.py` が `extension/dist/firefox` から作り、リリース資産に `prisma-webclip-firefox-<version>.xpi` として入る。バージョンは `extension/package.json` を正とし、アプリとは独立する。署名はしない。
- 自動更新が使うのは `prisma_<platform>_<arch>.zip` か `.tar.gz` のアーカイブで、中身はトップレベルに実行ファイル 1 つ。macOS は `prisma.app` を zip にしたもの。形式は `pkg/updater` の抽出条件に合わせ、`updater.go` の `updaterAssetName` がこの名前だけを選ぶ。
- インストーラーは Windows が NSIS（ユーザー単位、`prisma_windows_amd64_installer.exe`）、macOS が DMG（`prisma_darwin_<arch>.dmg`）、Linux が AppImage・deb・rpm。Linux は `-tags gtk3` でビルドし、deb と rpm の依存も GTK 3 と WebKit2GTK 4.1 に合わせる。
- アプリ内更新は Wails の `pkg/updater` と GitHub provider。起動後と 6 時間ごとに確認し、見つかれば自動でダウンロードと検証まで行う。適用は利用者の確認後。状態は `prisma:update` イベントで画面に届く。設定画面の「情報」から手動で確認したときは、確認の通信失敗も画面に表示する。
- Android では設定画面の「アップデートを確認」が GitHub Releases を照会し、新しければシステムブラウザでリリースページを開く。アプリ内ではダウンロードもインストールもしない。
- Android の APK は固定のリリースキーストアで署名する。キーストアは GitHub Secrets（`ANDROID_KEYSTORE_BASE64`、`ANDROID_KEYSTORE_PASSWORD`、`ANDROID_KEY_ALIAS`、`ANDROID_KEY_PASSWORD`）に置き、CI が復元して apksigner で署名を確かめる。別の鍵で署名すると上書きインストールできない。アプリ ID は `com.sousiomine.prisma`、versionCode はタグのバージョンから `major*1000000 + minor*1000 + patch` で計算する。

## ブラウザ拡張

- `extension/` は Chrome と Firefox の Manifest V3 拡張。同じ TypeScript から `bun run build` で `dist/chrome` と `dist/firefox` を作る。権限は `activeTab`、`scripting`、`storage`、`contextMenus`、`alarms` と `http://127.0.0.1/*` だけにする。
- 拡張は表示中の DOM から URL・タイトル・本文 HTML を取り、`127.0.0.1` のブリッジへ POST する。アプリ側は既存の Web クリップ抽出でメモにし、画像を添付に保存する。HTML が空でもリンクとタイトルのメモになる。
- 本文の抽出は `internal/core/webclip_extract.go` の `extractClipPage`。本文の根を `<article>`、`role="article"`、`<main>`、`body` の順に絞る（`<article>` が複数なら共通の親）。`<p>` や見出しだけでなく、div や span しかないテキストも段落にする。ボタン、`role` 付きの操作要素、`hidden`・`aria-hidden`・`sr-only` などの非表示要素は除き、アバターや小アイコンの画像も除く。`og:description` が本文のブロックと重なるときは重ねて書かない。HTML を直接取得するとき（Android の共有）は、X の投稿 URL なら公式の oEmbed（`https://publish.twitter.com/oembed`）から本文・著者・日付を取る。それ以外の URL は普通に HTML を取得する。
- ブリッジは `internal/bridge` にあり、`127.0.0.1` の 47823〜47832 番を順に試す。`/v1/ping` 以外は初回ペアリングで拡張が生成したトークンを `Authorization: Bearer` に要求する。許可はアプリのダイアログで行い、トークンは端末設定に保存する。Web ページ由来の `Origin` は拒否する。
- ブリッジが保存したメモはファイル監視では通知されない（索引はすでに更新済みのため）。保存の応答を書いたあとに `prisma:library-changed` を出し、手前のウィンドウでも一覧が自動で読み直されるようにする。
- 拡張のポップアップは、接続済みなら通信の応答を待たずに保存画面を出す。接続先と保存先は裏で確かめて更新し、ページの読み取りは保存を押す前に始めておく。
- 保存先は端末設定 `webClip` に持ち、設定画面の「ウェブクリップ」からノートブックかライブラリのトップレベルを選ぶ。ライブラリIDだけ入れてノートブックIDが空ならトップレベル。未設定なら最初のライブラリのルートに `Webクリップ` ノートブックを作って保存する。Android の共有メニューから保存したメモも同じ保存先へ入り、別のライブラリが保存先ならそのライブラリへ切り替えて開く。
- デスクトップ版はウィンドウを閉じても破棄せず隠してトレイに常駐する。二重起動では既存のウィンドウを開く。Windows では、起動中のウィンドウがすべて現在の仮想デスクトップにないときは、同じプロセス内にそのデスクトップで新しいウィンドウを開く。現在のデスクトップにウィンドウがあれば、隠れていてもそれを前面に出す。終了はトレイの「終了」か設定画面の「Prismaを終了」から行い、全ウィンドウの保存が終わってから終了する。
- Windows ではフォーカス復帰後に `windows_focus.go` が40ms遅れてウィンドウを再フォーカスする。Wails v3.1.0がウィンドウ有効化中に同期してMoveFocusを呼び、SweetIMEなどのIMEで変換中の文字が表示されなくなる問題への回避策。Wails更新で#6596相当が入ったら外す。
- ログイン時の自動起動は初期値で有効。ログイン起動は `--autostart` 付きで行われ、ウィンドウを隠したまま始まる。設定画面の「起動」で切り替え、端末設定の `autostart` に保存する。Linux と Windows は Wails の Autostart を使い、macOS は `--autostart` を渡すため自前の LaunchAgent plist を書く。
- 拡張を変えたら `cd extension && bun run check && bun run build` も通す。Chrome は `--load-extension` で読み込み、Firefox は一時アドオンとして `dist/firefox` を読み込んで確認する。

## CLI

- `cmd/prisma` が単体の `prisma` コマンド。Wails を起動せず `internal/core` を直接使い、アプリと同じライブラリフォルダ・端末設定・索引を共有する。
- 出力は既定が整形テキスト。`--json` を付けたときだけ `{"ok":true,"data":…}` か `{"ok":false,"error":{"code":…}}` を標準出力に1つ返す。終了コードは 0 成功、1 入力・内容エラー、2 見つからない・曖昧、3 I/O・内部エラー。
- メモ本文を書き換えるコマンドは持たない。`memo path` と `memo create` が絶対パスを返し、利用者は HTML ファイルを直接編集する。`memo touch` が `prisma:updated` と索引を更新し、`memo check` がメタ情報・エディタが扱うタグ・添付参照を検査する。`memo get` と `memo search` は本文を Markdown にして返す。`memo tag` はタグを追加・削除・全消去し、`--add` と `--remove` は複数回指定できる。`memo list` と `memo search` は `--tag <tag>` でタグを絞り込める。
- 対象は ID のほか、一意な名前・タイトル・パスと 8 文字以上の ID 接頭辞。複数一致したら推測せず候補を返す。読み取りの前に対象ライブラリを再スキャンする。
- `internal/htmlmd` が HTML から Markdown への変換、`internal/memocheck` がメモファイルの検査。`memo check` の許容タグは Tiptap のスキーマに合わせ、エディタの拡張を変えたら更新する。
- ビルドは `go build -o bin/prisma-cli ./cmd/prisma`。リリース資産の実行ファイル名は `prisma` または `prisma.exe`。テストは `go test ./internal/cli/...` ほか `go test ./internal/...` に含まれる。
- `prisma update` は CLI 自身を更新する。リリースの `prisma_cli_<os>_<arch>.tar.gz` か `.zip` をダウンロードし、`SHA256SUMS` の SHA-256 と照合してから実行中の実行ファイルを置き換える。`--check` は確認だけ。確認結果は DataDir の `update-check.json` に 6 時間キャッシュし、新しいバージョンがあれば他のコマンドの標準エラー出力と `--json` の `update` フィールドで知らせる。semver でない開発ビルドでは確認も更新もしない。
- `install.sh` は CLI のインストーラー。`curl -fsSL https://github.com/SousiOmine/Prisma/releases/latest/download/install.sh | sh` で最新リリースの `prisma_cli_<os>_<arch>.tar.gz` を `SHA256SUMS` と照合して `~/.local/bin` に置く。`--version X.Y.Z`、`--dir DIR`、環境変数 `PRISMA_INSTALL_DIR` を取る。リリース資産に含める。

## 構成と約束

- `main.go` が Wails の起動。`appservice.go` の `AppService` が唯一の Wails サービスで、公開メソッドがバインディングになる。
- ロジックは `internal/`、画面は `frontend/src/`。`frontend/bindings/` は生成物なので触らない。状態は `App.svelte` と `frontend/src/lib/` の小さな状態・ヘルパーモジュールが持ち、子は props とコールバックだけを受け取る。`EditorPane` がエディタと保存を持ち `flush()` を export する。画面の文字は日本語。
- Go は標準スタイルでエラーは日本語。SQL は明示的に書き、`internal/store` 以外から触らない。TypeScript は strict、Svelte 5 の runes、CSS はトークンだけを使う。
- 変更したら `go test ./internal/...`、`go test -tags gtk3 .`、`cd frontend && bun run check && bun run test`、`wails3 build EXTRA_TAGS=gtk3` を通す。画面の変更は起動して確認する。GTK 4.10 未満の Linux では gtk3 タグを使う。
- コミット前に `jevlint hook --staged` を通し、変更したファイルの複雑度や行数が HEAD より悪化していないか確かめる。git の pre-commit フックは `jevlint init --pre-commit` で同じコマンドを入れる。止まったら関数やファイルを分けてからコミットする。
- CLI を変えたら `go test ./internal/cli/... ./internal/htmlmd/... ./internal/memocheck/...` と `go build ./cmd/prisma` も通す。
- Android は `wails3 task android:build` でデバッグビルド、`wails3 task android:package:fat` で arm64 と x86_64 の release APK を `bin/prisma.apk` に作る。ANDROID_HOME、NDK、JDK 17 以上が要る。Android では端末設定・索引・ライブラリをアプリ専用領域に置き、自動更新は行わない。既存のフォルダを開くときは Wails のダイアログを使わず、`WailsJSBridge.pickLibraryFolder()` から端末のフォルダ選択画面（`ACTION_OPEN_DOCUMENT_TREE`）を開き、結果を `prisma:library-folder` イベントで受け取ってツリー URI のパスを `AppService.AddLibrary` に渡す。パスで読み書きするため Android 11 以上では `MANAGE_EXTERNAL_STORAGE` を許可してもらう。共有ストレージは inotify が届かないので、Android では 3 秒ごとの再スキャンで外部の変更に追いつく。ソフトウェアキーボードの高さは Android 15 以降だけ `common:keyboard` イベント（`keyboard_android.go` の `application.Android.SetKeyboardWatch(true)`、それ未満は `WailsBridge.java` で監視しない）で受け取り、`--safe-bottom` をシステムバーの余白とキーボードの高さの高い方にする。戻る操作は `OnBackPressedDispatcher` に登録したコールバックで受け、`window.__prismaAndroidBack()` が `handled` を返す間は消費する。Android 16 では `onBackPressed()` が呼ばれないため、オーバーライドで実装しない。
- 環境変数は `PRISMA_CONFIG_DIR`、`PRISMA_DATA_DIR`、`PRISMA_LIBRARY_DIR`、`PRISMA_UPDATE_API_BASE`。`PRISMA_INSTALL_API_BASE` と `PRISMA_INSTALL_DOWNLOAD_BASE` は `install.sh` の取得先を差し替える検証用。バインディング再生成は `wails3 generate bindings -ts -i -clean=true -f "-tags gtk3"`。
- コミットは Conventional Commits 風の接頭辞と日本語の要約。このファイルを大きくしない。詳細はコードを読む。
- やらないこと: ブロック編集、Markdown 記法の露出、Word 並みのレイアウト、独自の暗号化とロック、組み込みのクラウド同期、同期する SQLite 索引、専用検索エンジンと ORM、初期版での過去版保存。
