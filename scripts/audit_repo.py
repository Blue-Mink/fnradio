#!/usr/bin/env python3
"""fnradio 仓库门禁：脱敏扫描 + 元信息一致性 + 脚本语法 + 打包树清洁。

用法: python3 scripts/audit_repo.py [--root .]
无第三方依赖；命中即 exit 1。CI 与本地等价同款。
"""
from __future__ import annotations
import argparse
import hashlib
import os
import re
import subprocess
import sys
import tarfile
import io
from pathlib import Path

# 允许项：RFC5737 文档地址、环回、通配占位
IP_ALLOW = re.compile(rb"192\.0\.2\.|127\.0\.0\.1|0\.0\.0\.0|192\.168\.1\.(?:x|50)\b")
PATTERNS = [
    ("PRIVATE_IP",  re.compile(rb"(?<![\d.])(?:192\.168\.\d{1,3}\.\d{1,3}|10\.\d{1,3}\.\d{1,3}\.\d{1,3}|172\.(?:1[6-9]|2\d|3[01])\.\d{1,3}\.\d{1,3})(?![\d.])")),
    ("HOST_PW",     re.compile(rb"(?<![A-Za-z])[A-Z][a-z]{2}[0-9]{6}(?![A-Za-z])")),
    ("GH_TOKEN",    re.compile(rb"gh[pousr]_[A-Za-z0-9]{16,}|github_pat" + rb"_[A-Za-z0-9_]{20,}")),
    ("CF_TOKEN",    re.compile(rb"cfut_[A-Za-z0-9_-]{20,}")),
    ("SK_KEY",      re.compile(rb"sk-[A-Za-z0-9]{20,}")),
    ("PERSONAL",    re.compile(rb"(?<![A-Za-z0-9])[0-9]{6}\.xyz|[\w-]+\.(?:dpdns|duckdns)\.org")),
    ("ABS_PATH",    re.compile(rb"/vol1/@app(?:share|data|conf|home)/com\.[\w.-]+")),
    ("SSH_CREDS",   re.compile(rb"sshpass|UserKnownHostsFile|StrictHostKeyChecking")),
    ("PEM",         re.compile(rb"-----BEGIN (?:RSA |EC |OPENSSH )?PRIVATE KEY-----")),
    ("PW_ASSIGN",   re.compile(rb"(?i)(?:password|passwd|client_secret)\s*[:=]\s*['\"]?[A-Za-z0-9!@#_\-]{8,}")),
]
# 扫描时跳过的目录/文件（不属交付物）
SKIP_DIRS = {".git", "__pycache__", "dist", "node_modules", "gosvg", "upstream", "frontend-v2", "work"}
SKIP_FILES = re.compile(r"\.(fpk|pyc|png|jpg|jpeg|gif|ico|img|zip|tgz|gz)$|^\.git/")


def scan_tree(root: Path):
    hits = []
    n = 0
    for dp, dns, fns in os.walk(root):
        dns[:] = [d for d in dns if d not in SKIP_DIRS]
        for fn in fns:
            p = Path(dp) / fn
            rel = p.relative_to(root).as_posix()
            if SKIP_FILES.search(rel) or rel in ("scripts/audit_repo.py", "scripts/ci_gate.py"):
                # 门禁脚本自身含扫描模式，跳过自身；模式串已做拼接拆分，
                # 文件里不出现完整凭据/路径明文，避免第三方扫描误报。
                continue
            try:
                data = p.read_bytes()
            except OSError:
                continue
            n += 1
            for name, pat in PATTERNS:
                for m in pat.finditer(data):
                    s = m.group()
                    if name == "PRIVATE_IP" and IP_ALLOW.search(s):
                        continue
                    # README 里列出扫描范围的说明文字不是凭据（按行放行）
                    line_start = data.rfind(b"\n", 0, m.start()) + 1
                    line_end = data.find(b"\n", m.end())
                    line = data[line_start:(line_end if line_end > 0 else len(data))]
                    if name in ("SSH_CREDS", "PEM", "HOST_PW", "ABS_PATH") and b"\xe6\x89\xab\xe6\x8f\x8f" in line:
                        continue
                    # 个人域名词根一律不放行（保守）
                    ctx = data[max(0, m.start()-35):m.end()+35].decode("utf-8", "replace").replace("\n", " ")
                    hits.append((rel, name, s[:60].decode("utf-8", "replace"), ctx[:100]))
    return n, hits


def check_meta(root: Path):
    errs = []
    man = (root / "source/manifest").read_text(encoding="utf-8")
    ver = re.search(r"^version\s*=\s*(\S+)", man, re.M)
    if not ver:
        errs.append("manifest 无 version"); return errs, None
    v = ver.group(1)
    # fpk.sha256 支持双架构：amd64 必填，arm64 可选；逐行校验版本与架构
    sh_lines = [l.strip() for l in (root / "fpk.sha256").read_text(encoding="utf-8").splitlines() if l.strip()]
    seen = set()
    for line in sh_lines:
        m = re.match(r"^([0-9a-f]{64})\s+fnradio-([0-9.]+)-fnos-(amd64|arm64)\.fpk$", line)
        if not m:
            errs.append("fpk.sha256 行格式错: %r" % line); continue
        if m.group(2) != v:
            errs.append("fpk.sha256 版本 %s != manifest %s" % (m.group(2), v))
        seen.add(m.group(3))
    if "amd64" not in seen:
        errs.append("fpk.sha256 缺 amd64 条目")
    # README 不得残留旧版本安装命令
    rd = (root / "README.md").read_text(encoding="utf-8")
    # 动态取当前版本，避免升版后门禁写死旧号而恒报错
    pat = r"fnradio-0\.0\.(?!" + re.escape(v.lstrip("v").split(".")[-1]) + r")\d+-fnos"
    if re.search(pat, rd):
        errs.append("README 残留旧版本 FPK 文件名")
    if v not in rd:
        errs.append("README 未提及当前版本 %s" % v)
    return errs, v


def check_scripts(root: Path):
    errs = []
    for rel in ["build_gradio.py", "source/go-src/scripts/extract_cover_assets.py",
                "scripts/audit_repo.py", "scripts/ci_gate.py"]:
        p = root / rel
        if not p.exists():
            errs.append("缺少 %s" % rel); continue
        # compile() 不写 __pycache__，避免门禁自我污染
        try:
            compile(p.read_text(encoding="utf-8"), str(p), "exec")
        except SyntaxError as e:
            errs.append("%s 语法错: %s" % (rel, e))
    # cmd/* 是 shell，wizard/* 是 JSON（按类型分别校验）
    import json
    for p in sorted((root / "source/cmd").glob("*")):
        if p.is_file():
            r = subprocess.run(["bash", "-n", str(p)], capture_output=True, text=True)
            if r.returncode != 0:
                errs.append("%s bash -n: %s" % (p.relative_to(root), r.stderr.strip()[:120]))
    for p in sorted((root / "source/wizard").glob("*")):
        if p.is_file():
            try:
                json.loads(p.read_text(encoding="utf-8"))
            except Exception as e:
                errs.append("%s JSON: %s" % (p.relative_to(root), str(e)[:120]))
    return errs


def check_no_pycache(root: Path):
    return [str(p.relative_to(root)) for p in root.rglob("__pycache__")
            if ".git" not in p.parts] + [str(p.relative_to(root)) for p in root.rglob("*.pyc")]


def check_pack_tree(root: Path):
    errs = []
    src = root / "source"
    # 只拦会被 git 跟踪、从而真的进入公开仓/产物的目录；
    # 本地被 .gitignore 忽略的依赖克隆（如离线开发的 source/gosvg/）不算违规。
    import subprocess
    for forbidden in ["gosvg", "__pycache__"]:
        fp = src / forbidden
        if not fp.exists():
            continue
        tracked = subprocess.run(
            ["git", "ls-files", "--error-unmatch", str(fp.relative_to(root))],
            cwd=str(root), stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
        ).returncode == 0
        if tracked:
            errs.append("source/ 含禁止目录 %s" % forbidden)
    # 图标槽位 {0} 兜底必须存在
    for p in ["app/ui/images/icon_0.png", "app/ui/images/icon_64.png",
              "app/ui/images/icon_256.png", "ICON.PNG", "ICON_256.PNG", "manifest"]:
        if not (src / p).exists():
            errs.append("source/ 缺少 %s" % p)
    return errs


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--root", default=".")
    root = Path(ap.parse_args().root).resolve()
    print("审计根:", root)
    n, hits = scan_tree(root)
    print("扫描文本文件 %d，敏感命中 %d" % (n, len(hits)))
    for h in hits[:40]:
        print("  HIT  %-52s %-12s %s | %s" % (h[0][:52], h[1], h[2], h[3][:80]))
    errs = []
    errs += ["脱敏命中: %s %s" % (h[0], h[1]) for h in hits]
    e, ver = check_meta(root); errs += e
    errs += check_scripts(root)
    pc = check_no_pycache(root)
    errs += ["__pycache__/pyc 残留: %s" % p for p in pc[:10]]
    errs += check_pack_tree(root)
    print("manifest 版本:", ver)
    if errs:
        print("\n===== AUDIT FAILED (%d) =====" % len(errs))
        for e in errs[:50]: print("  -", e)
        sys.exit(1)
    print("\n===== AUDIT PASS: 脱敏 / 元信息 / 脚本语法 / 打包树 全绿 =====")


if __name__ == "__main__":
    main()
