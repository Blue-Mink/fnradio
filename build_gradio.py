#!/usr/bin/env python3
"""世界之声 FPK 打包：源树排除缓存/依赖后 fnpack build，产物按版本命名。

用法: python3 build_gradio.py
产物: dist/fnradio-<version>-fnos-amd64.fpk (+ .sha256)

路径全部相对本文件，不含任何主机/工作区绝对路径。
fnpack 由 FNPACK_BIN 指定（默认 PATH 里的 fnpack）。
"""
import hashlib
import os
import re
import shutil
import subprocess
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent
SRC = ROOT / "source"
DIST = ROOT / "dist"
FNPACK = os.environ.get("FNPACK_BIN", "fnpack")

IGNORE = shutil.ignore_patterns(
    "__pycache__", "*.pyc", ".git", ".gitignore",
    "*.bak*", "go-src", "gosvg", "*_TODO.md",
)


def read_version(manifest_path: Path) -> str:
    for line in manifest_path.read_text(encoding="utf-8").splitlines():
        m = re.match(r"^\s*version\s*=\s*(\S+)", line)
        if m:
            return m.group(1)
    raise RuntimeError("version not found in manifest")


def main() -> None:
    version = read_version(SRC / "manifest")
    print("版本:", version)
    DIST.mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory() as tmp:
        tree = Path(tmp) / "source"
        shutil.copytree(SRC, tree, ignore=IGNORE)
        leftover = [p for p in tree.rglob("*")
                    if p.name == "__pycache__" or p.suffix == ".pyc"]
        if leftover:
            raise RuntimeError("仍有 __pycache__/pyc 残留: %s" % leftover)
        print("打包树干净（无 __pycache__/pyc）")
        r = subprocess.run([FNPACK, "build", "-d", str(tree)],
                           cwd=tmp, capture_output=True, text=True)
        print(r.stdout)
        if r.returncode != 0:
            print("STDERR:", r.stderr)
            raise RuntimeError("fnpack build 失败 rc=%d" % r.returncode)
        products = [f for f in os.listdir(tmp) if f.endswith(".fpk")]
        if not products:
            raise RuntimeError("未找到 FPK 产物")
        dst = DIST / ("fnradio-%s-fnos-amd64.fpk" % version)
        shutil.copy2(Path(tmp) / products[0], dst)
        sha = hashlib.sha256(dst.read_bytes()).hexdigest()
        (DIST / (dst.name + ".sha256")).write_text(
            "%s  %s\n" % (sha, dst.name), encoding="utf-8")
        print("产物: %s (%d bytes)" % (dst, dst.stat().st_size))
        print("SHA256: %s" % sha)


if __name__ == "__main__":
    main()
