#!/bin/sh
# Prisma CLI のインストーラー。
#
# GitHub Releases の prisma_cli_<os>_<arch>.tar.gz を取得し、同じリリースの
# SHA256SUMS と照合してから prisma をインストール先へ置く。
#
#   curl -fsSL https://github.com/SousiOmine/Prisma/releases/latest/download/install.sh | sh
#
# オプションと環境変数は --help を参照。

set -eu

REPO="SousiOmine/Prisma"
API_BASE="${PRISMA_INSTALL_API_BASE:-https://api.github.com}"
DOWNLOAD_BASE="${PRISMA_INSTALL_DOWNLOAD_BASE:-https://github.com/${REPO}/releases/download}"

fail() {
	printf 'エラー: %s\n' "$1" >&2
	exit 1
}

usage() {
	cat <<'EOF'
Prisma CLI インストーラー

使い方:
  install.sh [--version X.Y.Z] [--dir DIR]

オプション:
  --version X.Y.Z  インストールするバージョン。省略時は最新リリース
  --dir DIR        インストール先のディレクトリ。省略時は ~/.local/bin
  -h, --help       この使い方を表示する

環境変数:
  PRISMA_INSTALL_DIR  インストール先のディレクトリ。--dir を指定したときは --dir が優先
EOF
}

version=""
dir=""
while [ $# -gt 0 ]; do
	case "$1" in
	--version)
		[ $# -ge 2 ] || fail "--version の値がありません"
		[ -n "$2" ] || fail "--version の値がありません"
		version="$2"
		shift 2
		;;
	--version=*)
		version="${1#--version=}"
		[ -n "$version" ] || fail "--version の値がありません"
		shift
		;;
	--dir)
		[ $# -ge 2 ] || fail "--dir の値がありません"
		dir="$2"
		shift 2
		;;
	--dir=*)
		dir="${1#--dir=}"
		shift
		;;
	-h|--help)
		usage
		exit 0
		;;
	*)
		fail "引数を解釈できません: $1（--help で使い方を表示）"
		;;
	esac
done

if [ -z "$dir" ]; then
	dir="${PRISMA_INSTALL_DIR:-}"
fi
if [ -z "$dir" ]; then
	[ -n "${HOME:-}" ] || fail "HOME が設定されていません。--dir でインストール先を指定してください"
	dir="$HOME/.local/bin"
fi
case "$dir" in
"~/"*)
	[ -n "${HOME:-}" ] || fail "~ を展開できません。--dir に絶対パスを指定してください"
	dir="${HOME}/${dir#??}"
	;;
esac
while [ "$dir" != "/" ] && [ "${dir%/}" != "$dir" ]; do
	dir="${dir%/}"
done

os=$(uname -s 2>/dev/null || printf unknown)
case "$os" in
Linux) os=linux ;;
Darwin) os=darwin ;;
*) fail "対応していない OS です: $os（Linux と macOS に対応）" ;;
esac
arch=$(uname -m 2>/dev/null || printf unknown)
case "$arch" in
x86_64|amd64) arch=amd64 ;;
arm64|aarch64) arch=arm64 ;;
*) fail "対応していない CPU です: $arch" ;;
esac
case "$os-$arch" in
linux-amd64|darwin-arm64|darwin-amd64) ;;
*) fail "$os $arch 向けの CLI は配布していません" ;;
esac
asset="prisma_cli_${os}_${arch}.tar.gz"

if command -v curl >/dev/null 2>&1; then
	fetch() {
		curl -fsSL --connect-timeout 15 --retry 2 -o "$2" "$1"
	}
elif command -v wget >/dev/null 2>&1; then
	fetch() {
		wget -q --timeout=15 --tries=3 -O "$2" "$1"
	}
else
	fail "curl または wget が見つかりません"
fi

tmp=$(mktemp -d "${TMPDIR:-/tmp}/prisma-install.XXXXXX") || fail "一時ディレクトリを作成できませんでした"
cleanup() {
	rm -rf "$tmp"
}
trap cleanup 0
trap 'exit 1' 1 2 15

if [ -n "$version" ]; then
	case "$version" in
	v[0-9]*.[0-9]*.[0-9]*) tag="$version" ;;
	[0-9]*.[0-9]*.[0-9]*) tag="v$version" ;;
	*) fail "バージョンの形式が正しくありません: $version（例: 0.1.7）" ;;
	esac
	case "$tag" in
	*[!0-9A-Za-z._-]*) fail "バージョンに使えない文字が含まれています: $version" ;;
	esac
else
	api_url="$API_BASE/repos/$REPO/releases/latest"
	fetch "$api_url" "$tmp/release.json" || fail "最新バージョンを取得できませんでした: $api_url（--version X.Y.Z でバージョンを指定すると、この確認を省いてインストールできます）"
	tag=$(sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$tmp/release.json" | head -n 1)
	[ -n "$tag" ] || fail "リリース情報からバージョンを読み取れませんでした: $api_url"
	case "$tag" in
	v[0-9]*.[0-9]*.[0-9]*) ;;
	*) fail "リリースのタグ名がバージョンの形ではありません: $tag" ;;
	esac
	case "$tag" in
	*[!0-9A-Za-z._-]*) fail "リリースのタグ名に使えない文字が含まれています: $tag" ;;
	esac
fi

sums_url="$DOWNLOAD_BASE/$tag/SHA256SUMS"
asset_url="$DOWNLOAD_BASE/$tag/$asset"
fetch "$sums_url" "$tmp/SHA256SUMS" || fail "リリース $tag の SHA256SUMS を取得できませんでした: $sums_url"
fetch "$asset_url" "$tmp/$asset" || fail "リリース $tag の $asset を取得できませんでした: $asset_url"

expected=$(awk -v file="$asset" '{ n = $2; sub(/^\*/, "", n); if (n == file) { print $1; exit } }' "$tmp/SHA256SUMS" | tr 'A-F' 'a-f')
[ -n "$expected" ] || fail "SHA256SUMS に $asset の記録がありません"
if command -v sha256sum >/dev/null 2>&1; then
	actual=$(sha256sum "$tmp/$asset" | awk '{ print $1 }')
elif command -v shasum >/dev/null 2>&1; then
	actual=$(shasum -a 256 "$tmp/$asset" | awk '{ print $1 }')
elif command -v openssl >/dev/null 2>&1; then
	actual=$(openssl dgst -sha256 "$tmp/$asset" | awk '{ print $NF }')
else
	fail "SHA-256 を計算できません。sha256sum、shasum、openssl のどれかが必要です"
fi
actual=$(printf '%s' "$actual" | tr 'A-F' 'a-f')
[ -n "$actual" ] || fail "SHA-256 を計算できませんでした"
[ "$actual" = "$expected" ] || fail "ダウンロードしたファイルの SHA-256 が SHA256SUMS と一致しません"

mkdir "$tmp/unpack" || fail "一時ディレクトリを作成できませんでした"
tar -xzf "$tmp/$asset" -C "$tmp/unpack" || fail "アーカイブを展開できませんでした: $asset"
[ -f "$tmp/unpack/prisma" ] || fail "アーカイブに prisma が含まれていません: $asset"

mkdir -p "$dir" 2>/dev/null || fail "インストール先のディレクトリを作成できません: $dir"
dir=$(cd "$dir" && pwd) || fail "インストール先を開けません: $dir"
dest="$dir/prisma"
[ -d "$dest" ] && fail "インストール先に prisma という名前のディレクトリがあります: $dest"
[ -w "$dir" ] || fail "インストール先に書き込めません: $dir（書き込み可能なディレクトリを --dir で指定してください）"
staged="$dir/.prisma-install.$$"
if ! cp "$tmp/unpack/prisma" "$staged" 2>/dev/null; then
	rm -f "$staged" 2>/dev/null || true
	fail "インストール先にコピーできません: $dir"
fi
chmod 755 "$staged" || { rm -f "$staged"; fail "実行権限を付けられません: $staged"; }
if ! mv -f "$staged" "$dest" 2>/dev/null; then
	rm -f "$staged" 2>/dev/null || true
	fail "実行ファイルを置き換えられません: $dest"
fi

installed=$("$dest" --version 2>/dev/null | head -n 1) || installed=""
if [ -z "$installed" ]; then
	printf 'Prisma CLI を %s に置きましたが、実行してバージョンを確認できませんでした。\n' "$dest" >&2
	printf '%s --version を実行して確認してください。\n' "$dest" >&2
	exit 1
fi
printf 'Prisma CLI %s を %s にインストールしました。\n' "$installed" "$dest"
case ":${PATH:-}:" in
*":$dir:"*) printf 'prisma --help で使い方を確認できます。\n' ;;
*)
	printf '\n%s は PATH に含まれていません。シェルの設定ファイル（~/.bashrc、~/.zshrc など）に次の行を追加してください:\n' "$dir"
	printf '  export PATH="%s:$PATH"\n' "$dir"
	printf '追加したらシェルを開き直し、prisma --help で使い方を確認できます。\n'
	;;
esac
