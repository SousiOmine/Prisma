"""Firefox 用の XPI を addons.mozilla.org（AMO）に unlisted で署名してもらう。

使い方: AMO_JWT_ISSUER と AMO_JWT_SECRET を環境変数に入れて
    python3 extension/sign_xpi.py [--timeout-min 30] [--api-base URL] [--out PATH]

XPI をアップロードし、検証を待ち、バージョンを登録し、アドオンの詳細に
署名済みファイルの URL が出るまで問い合わせ、署名済み XPI で
prisma-webclip-firefox-<version>.xpi を置き換える。

web-ext sign は承認待ちに /addons/addon/<guid>/versions/<id>/ を使うが、
2026-10 以降この URL が作成者の JWT にも 404 を返すことがある
（mozilla/web-ext#3913）。アドオンの詳細（/addons/addon/<guid>/）に
含まれる latest_unlisted_version.file.url なら取れる。

同じバージョンが AMO に登録済みならアップロードはしない。署名済みなら
そのファイルを取得し、署名待ちなら待つ。中身が手元の XPI と違うときは
version を上げる必要があるので失敗として終わる。
"""
import argparse
import base64
import hashlib
import hmac
import io
import json
import os
import sys
import time
import urllib.error
import urllib.parse
import urllib.request
import zipfile
from pathlib import Path

root = Path(__file__).resolve().parent
version = json.loads((root / "package.json").read_text(encoding="utf-8"))["version"]
manifest = json.loads((root / "dist" / "firefox" / "manifest.json").read_text(encoding="utf-8"))
guid = manifest["browser_specific_settings"]["gecko"]["id"]
xpi = root / f"prisma-webclip-firefox-{version}.xpi"
REDIRECT_CODES = (301, 302, 303, 307, 308)


class ApiError(Exception):
    def __init__(self, status: int, detail: str):
        super().__init__(f"AMO が {status} を返しました: {detail}")
        self.status = status


def build_opener() -> urllib.request.OpenerDirector:
    """リダイレクトを自動で追わない opener。追う処理は Amo.download が行う。"""
    opener = urllib.request.OpenerDirector()
    for handler in (
        urllib.request.ProxyHandler,
        urllib.request.HTTPHandler,
        urllib.request.HTTPSHandler,
        urllib.request.HTTPErrorProcessor,
        urllib.request.HTTPDefaultErrorHandler,
    ):
        opener.add_handler(handler())
    return opener


def make_jwt(issuer: str, secret: str) -> str:
    def b64url(data: bytes) -> str:
        return base64.urlsafe_b64encode(data).rstrip(b"=").decode("ascii")

    now = int(time.time())
    header = b64url(json.dumps({"alg": "HS256"}, separators=(",", ":")).encode())
    claims = {"iss": issuer, "jti": os.urandom(8).hex(), "iat": now, "exp": now + 60}
    payload = b64url(json.dumps(claims, separators=(",", ":")).encode())
    signing_input = f"{header}.{payload}".encode("ascii")
    signature = hmac.new(secret.encode("utf-8"), signing_input, hashlib.sha256).digest()
    return f"{header}.{payload}.{b64url(signature)}"


def xpi_entries(data: bytes, drop_meta: bool) -> dict[str, bytes]:
    """XPI 内のファイル名と中身。ディレクトリの項目と META-INF は除く。"""
    with zipfile.ZipFile(io.BytesIO(data)) as archive:
        return {
            n: archive.read(n)
            for n in archive.namelist()
            if not n.endswith("/") and not (drop_meta and n.startswith("META-INF/"))
        }


def has_signature_block(data: bytes) -> bool:
    try:
        with zipfile.ZipFile(io.BytesIO(data)) as archive:
            names = archive.namelist()
    except zipfile.BadZipFile:
        return False
    return any(n.startswith("META-INF/") and n.endswith((".rsa", ".sf", ".sig")) for n in names)


def check_signed(signed: bytes, unsigned: bytes) -> str | None:
    """署名済み XPI を確かめる。問題があれば理由、無ければ None。"""
    if not has_signature_block(signed):
        return "取得した XPI に署名ブロック（META-INF）がありません"
    try:
        left = xpi_entries(signed, True)
        right = xpi_entries(unsigned, False)
    except zipfile.BadZipFile:
        return "取得したファイルが XPI（zip）ではありません"
    if left == right:
        return None
    changed = sorted(n for n in left.keys() & right.keys() if left[n] != right[n])
    only_signed = sorted(left.keys() - right.keys())
    only_unsigned = sorted(right.keys() - left.keys())
    detail = ""
    if changed == ["manifest.json"]:
        # AMO は署名のときに manifest.json を書き換えることがある（gecko.update_url の追加など）。
        detail = "、manifest.json の差: " + str(manifest_diff(left["manifest.json"], right["manifest.json"]))
    return (
        f"{version} は別の内容の拡張で既に署名済みです。extension/package.json の version を上げてください"
        f"（中身が違う: {changed}、署名済みだけ: {only_signed}、手元だけ: {only_unsigned}{detail}）"
    )


def manifest_diff(a: bytes, b: bytes) -> list[str]:
    """2つの manifest.json で値が違うキーのパス（"gecko.update_url" など）を返す。"""
    def flatten(value: object, prefix: str, out: dict[str, str]) -> None:
        if isinstance(value, dict):
            for key, item in value.items():
                flatten(item, f"{prefix}.{key}" if prefix else str(key), out)
        else:
            out[prefix] = json.dumps(value, ensure_ascii=False, sort_keys=True)

    left: dict[str, str] = {}
    right: dict[str, str] = {}
    flatten(json.loads(a), "", left)
    flatten(json.loads(b), "", right)
    keys = sorted(left.keys() | right.keys())
    return [f"{k}: {left.get(k, '(なし)')} -> {right.get(k, '(なし)')}" for k in keys if left.get(k) != right.get(k)]


class Amo:
    """AMO の外部 API。認証ヘッダを毎回作る。"""

    def __init__(self, base: str, issuer: str, secret: str):
        self.base = base.rstrip("/") + "/"
        self.issuer = issuer
        self.secret = secret
        self.opener = build_opener()
        self.api_host = urllib.parse.urlsplit(self.base).netloc

    def auth_header(self) -> str:
        return f"JWT {make_jwt(self.issuer, self.secret)}"

    def send(self, request: urllib.request.Request) -> bytes:
        request.add_header("Accept", "application/json")
        request.add_header("User-Agent", "prisma-webclip-sign/1")
        request.add_header("Authorization", self.auth_header())
        try:
            with self.opener.open(request, timeout=120) as response:
                return response.read()
        except urllib.error.HTTPError as error:
            detail = error.read().decode("utf-8", "replace")[:2000]
            raise ApiError(error.code, detail) from None
        except (urllib.error.URLError, TimeoutError, OSError) as error:
            raise ConnectionError(f"{request.get_method()} {request.full_url} に接続できません: {error}") from None

    def get_json(self, url: str) -> dict:
        return self.parse_json(self.send(urllib.request.Request(url, method="GET")))

    def put_json(self, url: str, payload: dict) -> dict:
        body = json.dumps(payload).encode("utf-8")
        request = urllib.request.Request(url, data=body, method="PUT")
        request.add_header("Content-Type", "application/json")
        return self.parse_json(self.send(request))

    @staticmethod
    def parse_json(raw: bytes) -> dict:
        try:
            return json.loads(raw.decode("utf-8"))
        except (UnicodeDecodeError, json.JSONDecodeError):
            raise ApiError(0, f"JSON でない応答: {raw[:200]!r}") from None

    def upload(self, xpi_path: Path) -> str:
        boundary = "----prisma" + os.urandom(8).hex()
        parts = [
            f'--{boundary}\r\nContent-Disposition: form-data; name="channel"\r\n\r\nunlisted\r\n'.encode(),
            f'--{boundary}\r\nContent-Disposition: form-data; name="upload"; filename="{xpi_path.name}"\r\n'
            f"Content-Type: application/x-xpinstall\r\n\r\n".encode() + xpi_path.read_bytes() + b"\r\n",
            f"--{boundary}--\r\n".encode(),
        ]
        request = urllib.request.Request(self.base + "upload/", data=b"".join(parts), method="POST")
        request.add_header("Content-Type", f"multipart/form-data; boundary={boundary}")
        return self.parse_json(self.send(request))["uuid"]

    def download(self, url: str) -> bytes:
        """署名済み XPI を取る。別ホストへのリダイレクトでは認証ヘッダを送らない。"""
        for _ in range(5):
            request = urllib.request.Request(url, method="GET")
            request.add_header("User-Agent", "prisma-webclip-sign/1")
            if urllib.parse.urlsplit(url).netloc == self.api_host:
                request.add_header("Authorization", self.auth_header())
            try:
                with self.opener.open(request, timeout=120) as response:
                    return response.read()
            except urllib.error.HTTPError as error:
                location = error.headers.get("Location")
                if error.code not in REDIRECT_CODES or not location:
                    detail = error.read().decode("utf-8", "replace")[:500]
                    raise ApiError(error.code, detail) from None
                url = urllib.parse.urljoin(url, location)
            except (urllib.error.URLError, TimeoutError, OSError) as error:
                raise ConnectionError(f"GET {url} に接続できません: {error}") from None
        raise ConnectionError(f"GET {url} のリダイレクトが多すぎます")

    def latest_unlisted(self) -> dict | None:
        """このアドオンの最新の unlisted バージョン。アドオンが無ければ None。"""
        try:
            addon = self.get_json(f"{self.base}addon/{guid}/")
        except ApiError as error:
            if error.status == 404:
                return None  # まだアドオンが無い
            raise  # 401/403 はキーの誤りなので、そのまま失敗させる
        return addon.get("latest_unlisted_version") or None

    @staticmethod
    def signed_file(latest: dict | None) -> dict | None:
        """latest のバージョンがこの version で署名済みなら、その file を返す。"""
        latest = latest or {}
        file_info = latest.get("file") or {}
        if latest.get("version") == version and file_info.get("status") == "public" and file_info.get("url"):
            return file_info
        return None

    def wait_for_validation(self, upload_uuid: str, deadline: float) -> None:
        while True:
            result = self.get_json(f"{self.base}upload/{upload_uuid}/")
            if result.get("processed"):
                if result.get("valid"):
                    return
                sys.exit("AMO の検証に通りませんでした: " + json.dumps(result.get("validation"), ensure_ascii=False))
            if time.time() > deadline:
                sys.exit("AMO の検証待ちが時間切れになりました")
            time.sleep(5)

    def wait_for_signed_file(self, deadline: float) -> str:
        while True:
            latest = self.latest_unlisted()
            found = self.signed_file(latest)
            if found:
                return found["url"]
            if latest and latest.get("version") not in (None, version):
                sys.exit(
                    f"AMO の最新の unlisted バージョンが {latest.get('version')} です。"
                    f"{version} の署名は取得できません。extension/package.json の version を上げてください"
                )
            if time.time() > deadline:
                sys.exit("AMO の署名待ちが時間切れになりました")
            time.sleep(10)


def newer_version_error(latest: dict) -> None:
    sys.exit(
        f"AMO の最新の unlisted バージョンが {latest.get('version')} です。"
        f"{version} は登録できません。extension/package.json の version を上げてください"
    )


def submit(amo: Amo, deadline: float) -> str:
    """アップロードして署名済みファイルの URL を待つ。"""
    print(f"アップロード中: {xpi.name} ({version})")
    upload_uuid = amo.upload(xpi)
    amo.wait_for_validation(upload_uuid, deadline)
    print("検証に通りました。バージョンを登録します")
    amo.put_json(f"{amo.base}addon/{guid}/", {"version": {"upload": upload_uuid}})
    print("署名を待っています")
    return amo.wait_for_signed_file(deadline)


def sign(amo: Amo, deadline: float, out: Path) -> None:
    unsigned = xpi.read_bytes()
    latest = amo.latest_unlisted()
    existing = amo.signed_file(latest)
    if existing:
        # AMO は同じバージョン番号を二度受け付けない。署名済みならそれを使う。
        print(f"{version} は署名済みです。署名済み XPI を取得します")
        file_url = existing["url"]
    elif latest and latest.get("version") == version:
        # アップロード済みで署名待ち（前回の実行が途中で止まった場合）。
        print(f"{version} は登録済みです。署名を待ちます")
        file_url = amo.wait_for_signed_file(deadline)
    elif latest and latest.get("version"):
        newer_version_error(latest)
    else:
        file_url = submit(amo, deadline)
    signed = amo.download(file_url)
    problem = check_signed(signed, unsigned)
    if problem:
        sys.exit(problem)
    out.write_bytes(signed)
    print(f"署名済み XPI を保存しました: {out} ({len(signed)} bytes)")


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--timeout-min", type=int, default=30)
    parser.add_argument("--api-base", default=os.environ.get("AMO_API_BASE", "https://addons.mozilla.org/api/v5/addons/"))
    parser.add_argument("--out", type=Path, help="署名済み XPI の保存先（既定は pack_xpi.py の出力を置き換える）")
    args = parser.parse_args()
    issuer = os.environ.get("AMO_JWT_ISSUER", "")
    secret = os.environ.get("AMO_JWT_SECRET", "")
    if not issuer or not secret:
        sys.exit("AMO_JWT_ISSUER と AMO_JWT_SECRET を環境変数に設定してください")
    if not xpi.is_file():
        sys.exit(f"{xpi} がありません。先に bun run build と pack_xpi.py を実行してください")
    try:
        sign(Amo(args.api_base, issuer, secret), time.time() + args.timeout_min * 60, args.out or xpi)
    except (ApiError, ConnectionError) as error:
        sys.exit(str(error))


if __name__ == "__main__":
    main()
