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

同じバージョンが AMO に署名済みならアップロードはせず、その署名済み
ファイルを取ってくる。中身が手元の XPI と違うときは version を上げる
必要があるので失敗として終わる。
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
import urllib.request
import zipfile
from pathlib import Path

root = Path(__file__).resolve().parent
version = json.loads((root / "package.json").read_text(encoding="utf-8"))["version"]
manifest = json.loads((root / "dist" / "firefox" / "manifest.json").read_text(encoding="utf-8"))
guid = manifest["browser_specific_settings"]["gecko"]["id"]
xpi = root / f"prisma-webclip-firefox-{version}.xpi"


class ApiError(Exception):
    def __init__(self, status: int, detail: str):
        super().__init__(f"AMO が {status} を返しました: {detail}")
        self.status = status


def b64url(data: bytes) -> str:
    return base64.urlsafe_b64encode(data).rstrip(b"=").decode("ascii")


def make_jwt(issuer: str, secret: str) -> str:
    now = int(time.time())
    header = b64url(json.dumps({"alg": "HS256"}, separators=(",", ":")).encode())
    claims = {"iss": issuer, "jti": os.urandom(8).hex(), "iat": now, "exp": now + 300}
    payload = b64url(json.dumps(claims, separators=(",", ":")).encode())
    signing_input = f"{header}.{payload}".encode("ascii")
    signature = hmac.new(secret.encode("utf-8"), signing_input, hashlib.sha256).digest()
    return f"{header}.{payload}.{b64url(signature)}"


def same_contents(signed: bytes, unsigned: bytes) -> bool:
    """署名ブロック（META-INF/）を除いて、署名済みと手元の XPI の中身が同じか。"""
    try:
        with zipfile.ZipFile(io.BytesIO(signed)) as a, zipfile.ZipFile(io.BytesIO(unsigned)) as b:
            left = {n: a.read(n) for n in a.namelist() if not n.startswith("META-INF/")}
            right = {n: b.read(n) for n in b.namelist() if not n.startswith("META-INF/")}
            return left == right
    except zipfile.BadZipFile:
        return False


class Amo:
    """AMO の外部 API。認証ヘッダを毎回作る。"""

    def __init__(self, base: str, issuer: str, secret: str):
        self.base = base.rstrip("/") + "/"
        self.issuer = issuer
        self.secret = secret

    def call(self, method: str, url: str, body: bytes | None = None,
             content_type: str | None = None) -> bytes:
        request = urllib.request.Request(url, data=body, method=method)
        request.add_header("Authorization", f"JWT {make_jwt(self.issuer, self.secret)}")
        request.add_header("Accept", "application/json")
        request.add_header("User-Agent", "prisma-webclip-sign/1")
        if content_type:
            request.add_header("Content-Type", content_type)
        try:
            with urllib.request.urlopen(request, timeout=120) as response:
                return response.read()
        except urllib.error.HTTPError as error:
            detail = error.read().decode("utf-8", "replace")[:2000]
            raise ApiError(error.code, detail) from None

    def json(self, method: str, url: str, payload: dict | None = None) -> dict:
        body = None if payload is None else json.dumps(payload).encode("utf-8")
        content_type = None if body is None else "application/json"
        return json.loads(self.call(method, url, body, content_type).decode("utf-8"))

    def upload(self, xpi_path: Path) -> str:
        boundary = "----prisma" + os.urandom(8).hex()
        parts = [
            f'--{boundary}\r\nContent-Disposition: form-data; name="channel"\r\n\r\nunlisted\r\n'.encode(),
            f'--{boundary}\r\nContent-Disposition: form-data; name="upload"; filename="{xpi_path.name}"\r\n'
            f"Content-Type: application/x-xpinstall\r\n\r\n".encode() + xpi_path.read_bytes() + b"\r\n",
            f"--{boundary}--\r\n".encode(),
        ]
        data = self.call("POST", self.base + "upload/", b"".join(parts),
                         f"multipart/form-data; boundary={boundary}")
        return json.loads(data)["uuid"]

    def signed_file(self) -> dict | None:
        """このバージョンの署名済みファイルが AMO にあれば、その file を返す。"""
        try:
            addon = self.json("GET", f"{self.base}addon/{guid}/")
        except ApiError as error:
            if error.status in (401, 403, 404):
                return None  # まだアドオンが無い
            raise
        latest = addon.get("latest_unlisted_version") or {}
        file_info = latest.get("file") or {}
        if latest.get("version") == version and file_info.get("status") == "public" and file_info.get("url"):
            return file_info
        return None

    def wait_for_validation(self, upload_uuid: str, deadline: float) -> None:
        while True:
            result = self.json("GET", f"{self.base}upload/{upload_uuid}/")
            if result.get("processed"):
                if result.get("valid"):
                    return
                sys.exit("AMO の検証に通りませんでした: " + json.dumps(result.get("validation"), ensure_ascii=False))
            if time.time() > deadline:
                sys.exit("AMO の検証待ちが時間切れになりました")
            time.sleep(5)

    def wait_for_signed_file(self, deadline: float) -> str:
        while True:
            try:
                found = self.signed_file()
            except ApiError as error:
                if error.status != 404:
                    raise
                found = None
            if found:
                return found["url"]
            if time.time() > deadline:
                sys.exit("AMO の署名待ちが時間切れになりました")
            time.sleep(10)


def sign(amo: Amo, deadline: float, out: Path) -> None:
    unsigned = xpi.read_bytes()
    existing = amo.signed_file()
    if existing:
        # AMO は同じバージョン番号を二度受け付けない。署名済みならそれを使う。
        print(f"{version} は署名済みです。署名済み XPI を取得します")
        file_url = existing["url"]
    else:
        print(f"アップロード中: {xpi.name} ({version})")
        upload_uuid = amo.upload(xpi)
        amo.wait_for_validation(upload_uuid, deadline)
        print("検証に通りました。バージョンを登録します")
        amo.json("PUT", f"{amo.base}addon/{guid}/", {"version": {"upload": upload_uuid}})
        print("署名を待っています")
        file_url = amo.wait_for_signed_file(deadline)
    signed = amo.call("GET", file_url)
    if not same_contents(signed, unsigned):
        sys.exit(f"{version} は別の内容の拡張で既に署名済みです。extension/package.json の version を上げてください")
    out.write_bytes(signed)
    print(f"署名済み XPI を保存しました: {out} ({len(signed)} bytes)")


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--timeout-min", type=int, default=30)
    parser.add_argument("--api-base", default=os.environ.get("AMO_API_BASE", "https://addons.mozilla.org/api/v5/"))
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
    except ApiError as error:
        sys.exit(str(error))


if __name__ == "__main__":
    main()
