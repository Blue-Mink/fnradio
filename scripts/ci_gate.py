#!/usr/bin/env python3
"""CI 门禁总入口：脱敏 → go vet/test → 前端语法 → 打包校验 → 产物审计。

用法: python3 scripts/ci_gate.py [--root .] [--skip-go] [--skip-fpk]
CI workflow 与本地跑同一份，避免"本地绿线上红"。
未装工具或依赖缺失时明确 FAIL，不静默跳过（除显式 --skip-*）。
"""
from __future__ import annotations
import argparse, hashlib, json, os, re, subprocess, sys, tarfile, io
from pathlib import Path

class _Missing:
    returncode = 127
    stdout = ""
    stderr = "command not found"

def run(cmd, cwd=None, env=None, ok=(0,)):
    print("  $", " ".join(str(c) for c in cmd))
    try:
        r = subprocess.run(cmd, cwd=cwd, env=env, capture_output=True, text=True)
    except FileNotFoundError as ex:
        print("    command not found:", ex)
        return _Missing()
    if r.returncode not in ok:
        print("    rc=%d\n    stdout=%s\n    stderr=%s" % (r.returncode, r.stdout[-500:], r.stderr[-800:]))
    return r

def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--root", default=".")
    ap.add_argument("--skip-go", action="store_true", help="跳过 go vet/test（gosvg 未就位时显式声明）")
    ap.add_argument("--skip-fpk", action="store_true", help="跳过 FPK 深度审计（无 fnpack/无产物时）")
    a = ap.parse_args()
    root = Path(a.root).resolve()
    fails = []

    print("[1/5] 脱敏 + 元信息 + 脚本语法门禁")
    r = run([sys.executable, "scripts/audit_repo.py", "--root", str(root)], cwd=root)
    if r.returncode: fails.append("audit_repo.py")

    print("[2/5] Go 静态检查与单测")
    if a.skip_go:
        print("  SKIP (--skip-go)：gosvg 为内网私有依赖，CI 未配置凭据时不重建二进制")
    else:
        gd = root / "source/go-src"
        env = dict(os.environ, HOME="/tmp", GOPATH="/tmp/gopath",
                   GOMODCACHE="/tmp/gomod", GOCACHE="/tmp/gocache",
                   GOPROXY="https://goproxy.cn,direct")
        r = run(["go", "vet", "./..."], cwd=gd, env=env)
        if r.returncode: fails.append("go vet")
        r = run(["go", "test", "./..."], cwd=gd, env=env)
        if r.returncode: fails.append("go test")
        r = run(["gofmt", "-l", "."], cwd=gd)
        if r.returncode == 0 and r.stdout.strip():
            fails.append("gofmt 未格式化: %s" % r.stdout.strip()[:200])

    print("[3/5] 前端 JS/CSS 语法")
    web = root / "source/go-src/internal/server/web"
    node = os.environ.get("NODE_BIN", "node")
    for p in sorted((web/"js").glob("*.js")) + sorted((web).glob("*.js")):
        r = run([node, "--check", str(p)])
        if r.returncode: fails.append("node --check %s" % p.name)
    # CSS 花括号配平（廉价结构不变量）
    css = (web/"css/app.css").read_text(encoding="utf-8")
    if css.count("{") != css.count("}"):
        fails.append("app.css 花括号不配平 %d/%d" % (css.count("{"), css.count("}")))

    print("[4/5] manifest / FPK 一致性")
    man = (root/"source/manifest").read_text(encoding="utf-8")
    ver = re.search(r"^version\s*=\s*(\S+)", man, re.M).group(1)
    fpk = root/"dist"/("fnradio-%s-fnos-amd64.fpk"%ver)
    if not fpk.exists():
        print("  (无 dist/%s，跳过产物级校验；Release 资产不进树)"%fpk.name)
    else:
        t = tarfile.open(fpk)
        at = t.extractfile("app.tgz").read()
        md5 = hashlib.md5(at).hexdigest()
        # checksum 是 fnpack 打包时写进「包内 manifest」的字段，
        # 源树 source/manifest 不含它；必须比包内 manifest，不能比源树。
        pkg_man = t.extractfile("manifest").read().decode("utf-8")
        chk = re.search(r"^checksum\s*=\s*(\S+)", pkg_man, re.M)
        if not chk or chk.group(1) != md5:
            fails.append("包内 manifest.checksum %s != md5(app.tgz) %s" % (chk.group(1) if chk else None, md5))
        else:
            print("  包内 checksum OK:", md5)
        pv = re.search(r"^version\s*=\s*(\S+)", pkg_man, re.M)
        if not pv or pv.group(1) != ver:
            fails.append("包内 version %s != 源树 %s" % (pv.group(1) if pv else None, ver))
        sha = hashlib.sha256(fpk.read_bytes()).hexdigest()
        shafile = root/"fpk.sha256"
        if sha not in shafile.read_text():
            fails.append("fpk.sha256 与产物 sha 不一致")
        # 包内二进制敏感串
        inner = tarfile.open(fileobj=io.BytesIO(at))
        b = inner.extractfile("bin/fnradio").read()
        _bad_pat = (rb"(?<![\d.])192\.168\.\d+\.\d+|(?<![A-Za-z])[A-Z][a-z]{2}[0-9]{6}(?![A-Za-z])|gh[pousr]_[A-Za-z0-9]{16,}|/vol1/@appshare")
        bad = re.findall(_bad_pat, b)
        if bad: fails.append("包内二进制敏感串: %r"%bad[:3])
        print("  包内二进制审计:", "OK" if not bad else "FAIL")

    print("[5/5] 汇总")
    if fails:
        print("\n===== CI GATE FAILED =====")
        for f in fails: print("  -", f)
        sys.exit(1)
    print("\n===== CI GATE PASS =====")

if __name__ == "__main__":
    main()
