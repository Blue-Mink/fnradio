#!/usr/bin/env python3
"""从 radio_cover.py 提取资源 → Go assets（火焰/广播塔 PNG + 流派 SVG 字典 + fallback）。"""
import importlib.util
import json
import os
import sys

SRC = "literal:/tmp/fnradio-build/repo/fndepot-push/fnradio/source/app/bin/fnradio/radio_cover.py"
OUT = "literal:/tmp/fnradio-build/work/fnradio-go/internal/cover/assets"

spec = importlib.util.spec_from_file_location("radio_cover", SRC)
mod = importlib.util.module_from_spec(spec)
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
