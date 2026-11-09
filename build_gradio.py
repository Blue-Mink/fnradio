#!/usr/bin/env python3
"""世界之声 FPK 打包：源树排除 __pycache__/*.pyc 后 fnpack build，产物按版本命名。

用法: python3 build_gradio.py
产物: dist/fnradio-<version>-fnos-amd64.fpk
"""
import os
import re
import shutil
import subprocess
import tempfile

FNPACK = "literal:$HOME/.cache/fn-fpk-builder-skill/fnpack/1.2.3/linux-amd64/fnpack"
SRC = "literal:/tmp/fnradio-build/repo/fndepot-push/fnradio/source"
DIST = "literal:/tmp/fnradio-build/repo/fndepot-push/fnradio/dist"

IGNORE = shutil.ignore_patterns("__pycache__", "*.pyc", ".git", ".gitignore", "*.bak*", "go-src")


def read_version(manifest_path: str) -> str:
    for line in open(manifest_path, encoding="utf-8"):
        m = re.match(r"^\s*version\s*=\s*(\S+)", line)
        if m:
            return m.group(1)
    raise RuntimeError("version not found in manifest")


def main():
    version = read_version(os.path.join(SRC, "manifest"))
    print("版本:", version)

    os.makedirs(DIST, exist_ok=True)
    with tempfile.TemporaryDirectory() as tmp:
        tree = os.path.join(tmp, "source")
        shutil.copytree(SRC, tree, ignore=IGNORE)
        # 校验 __pycache__ 未混入
        leftover = []
        for root, dirs, files in os.walk(tree):
            if "__pycache__" in dirs or any(f.endswith(".pyc") for f in files):
                leftover.append(root)
        if leftover:
            raise RuntimeError("仍有 __pycache__/pyc 残留: %s" % leftover)
        print("打包树干净（无 __pycache__/pyc）")

        # fnpack build 产物落在 cwd，故切到临时目录执行
        r = subprocess.run([FNPACK, "build", "-d", tree], cwd=tmp, capture_output=True, text=True)
        print(r.stdout)
        if r.returncode != 0:
            print("STDERR:", r.stderr)
            raise RuntimeError("fnpack build 失败 rc=%d" % r.returncode)

        # fnpack 输出名（默认 appname.fpk），找到产物
        products = [f for f in os.listdir(tmp) if f.endswith(".fpk")]
        if not products:
            raise RuntimeError("未找到 FPK 产物")
        src_fpk = os.path.join(tmp, products[0])
        dst_fpk = os.path.join(DIST, "fnradio-%s-fnos-amd64.fpk" % version)
        shutil.copy2(src_fpk, dst_fpk)
        size = os.path.getsize(dst_fpk)
        print("产物: %s (%d bytes)" % (dst_fpk, size))

        # sha256
        import hashlib
        h = hashlib.sha256()
        with open(dst_fpk, "rb") as f:
            for chunk in iter(lambda: f.read(1 << 20), b""):
                h.update(chunk)
        sha = h.hexdigest()
        sha_path = dst_fpk + ".sha256"
        with open(sha_path, "w") as f:
            f.write("%s  %s\n" % (sha, os.path.basename(dst_fpk)))
        print("SHA256: %s" % sha)
        print("sha256 文件: %s" % sha_path)


if __name__ == "__main__":
    main()
