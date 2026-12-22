"""Firefox 用の XPI を extension/dist/firefox から作る。

使い方: python3 extension/pack_xpi.py [出力先]
出力先の既定は extension/prisma-webclip-firefox-<version>.xpi。
圧縮しない画像も含めて全ファイルを入れ、タイムスタンプを固定して
同じソースからは同じバイト列を作る。
"""
import json
import sys
import zipfile
from pathlib import Path

root = Path(__file__).resolve().parent
src = root / "dist" / "firefox"
version = json.loads((root / "package.json").read_text(encoding="utf-8"))["version"]
out = Path(sys.argv[1]) if len(sys.argv) > 1 else root / f"prisma-webclip-firefox-{version}.xpi"

if not (src / "manifest.json").is_file():
    sys.exit(f"{src} に manifest.json がありません。先に bun run build を実行してください。")

with zipfile.ZipFile(out, "w") as z:
    for path in sorted(src.rglob("*")):
        if not path.is_file():
            continue
        info = zipfile.ZipInfo(path.relative_to(src).as_posix(), date_time=(1980, 1, 1, 0, 0, 0))
        info.compress_type = zipfile.ZIP_DEFLATED
        info.external_attr = 0o644 << 16
        z.writestr(info, path.read_bytes())

with zipfile.ZipFile(out) as z:
    manifest = json.loads(z.read("manifest.json"))
    names = z.namelist()
if manifest["version"] != version:
    sys.exit(f"manifest.json の version が package.json と違います: {manifest['version']} != {version}")
print(f"{out.name} ({out.stat().st_size} bytes, version {version}, {len(names)} files)")
