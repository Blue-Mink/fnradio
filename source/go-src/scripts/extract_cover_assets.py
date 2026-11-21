#!/usr/bin/env python3
"""从 radio_cover.py 提取资源 → Go assets（火焰/广播塔 PNG + 流派 SVG 字典 + fallback）。

用法（路径均可由环境变量覆盖，默认按仓库相对位置推导）：
  SRC=/path/to/radio_cover.py OUT=/path/to/internal/cover/assets python3 extract_cover_assets.py
"""
import importlib.util
import json
import os

HERE = os.path.dirname(os.path.abspath(__file__))
# 仓库根：scripts/ → go-src/ → source/ → 仓库根
REPO_ROOT = os.path.normpath(os.path.join(HERE, "..", "..", ".."))
SRC = os.environ.get("FNRADIO_COVER_SRC", os.path.join(REPO_ROOT, "..", "work", "fnradio", "radio_cover.py"))
OUT = os.environ.get("FNRADIO_COVER_OUT", os.path.join(HERE, "..", "internal", "cover", "assets"))

spec = importlib.util.spec_from_file_location("radio_cover", SRC)
mod = importlib.util.module_from_spec(spec)
import sys
sys.modules["radio_cover"] = mod
spec.loader.exec_module(mod)

os.makedirs(OUT, exist_ok=True)

# 火焰 / 广播塔 PNG（base64 已解码为 bytes）
with open(os.path.join(OUT, "flame.png"), "wb") as f:
    f.write(mod._FLAME_PNG)
with open(os.path.join(OUT, "tower.png"), "wb") as f:
    f.write(mod._TOWER_PNG)

# 流派 SVG 字典 + fallback
data = {
    "fallback": mod._TAG_FALLBACK_SVG,
    "icons": dict(mod._TAG_ICON_SVGS),
}
with open(os.path.join(OUT, "tag_icons.json"), "w", encoding="utf-8") as f:
    json.dump(data, f, ensure_ascii=False, indent=2)

print("flame.png:", len(mod._FLAME_PNG), "bytes")
print("tower.png:", len(mod._TOWER_PNG), "bytes")
print("tag icons:", len(mod._TAG_ICON_SVGS), "entries")
print("fallback len:", len(mod._TAG_FALLBACK_SVG))
