#!/usr/bin/env python3
"""从 radio_cover.py 提取资源 → Go assets（PNG + 流派 SVG 字典 + fallback）。

用法: python3 extract_cover_assets.py --src <radio_cover.py> --out <assets-dir>
两个路径都必须显式给出；脚本内不含任何主机/工作区绝对路径。
"""
import argparse
import importlib.util
import json
import sys
from pathlib import Path


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--src", required=True, help="radio_cover.py 路径")
    ap.add_argument("--out", required=True, help="Go assets 输出目录")
    a = ap.parse_args()
    src, out = Path(a.src).resolve(), Path(a.out).resolve()
    if not src.is_file():
        raise SystemExit("源文件不存在: %s" % src)

    spec = importlib.util.spec_from_file_location("radio_cover", src)
    mod = importlib.util.module_from_spec(spec)
    sys.modules["radio_cover"] = mod
    spec.loader.exec_module(mod)

    out.mkdir(parents=True, exist_ok=True)
    (out / "flame.png").write_bytes(mod._FLAME_PNG)
    (out / "tower.png").write_bytes(mod._TOWER_PNG)
    data = {"fallback": mod._TAG_FALLBACK_SVG,
            "icons": dict(mod._TAG_ICON_SVGS)}
    (out / "tag_icons.json").write_text(
        json.dumps(data, ensure_ascii=False, indent=2), encoding="utf-8")

    print("flame.png:", len(mod._FLAME_PNG), "bytes")
    print("tower.png:", len(mod._TOWER_PNG), "bytes")
    print("tag icons:", len(mod._TAG_ICON_SVGS), "entries")
    print("fallback len:", len(mod._TAG_FALLBACK_SVG))


if __name__ == "__main__":
    main()
