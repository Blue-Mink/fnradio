#!/usr/bin/env python3
"""fnradio 应用图标生成 —— store-icons 验收版精修 squircle 蒙版 + 全系列逐尺寸高清槽位。

蒙版链（hd_mask2.alpha_poly，2026-09-20 用户验收）：官方 224 剖面 → SavGol 削 ±1 量化噪声
→ PCHIP 单调样条 → 角/直边交界 cos² 曲率渐消 → 上半镜像保四角一致 → ss× 超采样闭合多边形
→ BOX 降采样（双向各向同性 AA）→ 轻高斯拉宽过渡带。角弧零抖动、无台阶、无振铃。

槽位口径：icon_64/128/256/512 逐尺寸诚实渲染（64/128 加 UnsharpMask 小尺寸光学补偿），
icon_0 与根 ICON.PNG/ICON_256.PNG 用 512 大图（服务端原样返回不缩放，详情弹窗也清晰）。
"""
from __future__ import annotations
import hashlib
import sys
from pathlib import Path
from PIL import Image, ImageFilter

WS = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(WS / 'work/store_icon'))
from hd_mask2 import alpha_poly  # noqa: E402


def render_slot(master: Image.Image, size: int, unsharp_pct: int = 0) -> Image.Image:
    im = master.resize((size, size), Image.LANCZOS).convert('RGBA')
    mask = alpha_poly(size)
    im.putalpha(Image.composite(im.getchannel('A'), Image.new('L', im.size, 0), mask))
    if unsharp_pct:
        im = im.filter(ImageFilter.UnsharpMask(radius=1.1, percent=unsharp_pct))
    return im


def main():
    src = Path(sys.argv[1]) if len(sys.argv) > 1 else WS / 'media/573C9CFA8D24A37BBB42A0E57454AD29.png'
    out = Path(sys.argv[2]) if len(sys.argv) > 2 else WS / 'work/fnradio/icon/hd2'
    out.mkdir(parents=True, exist_ok=True)

    # 裁切构图：元素居中（1050,1095），边长 1480，元素占幅 ~70%，保留柔和投影
    im = Image.open(src).convert('RGB')
    side, cx, cy = 1480, 1050, 1095
    x0, y0 = cx - side // 2, cy - side // 2
    master = im.crop((x0, y0, x0 + side, y0 + side)).resize((2048, 2048), Image.LANCZOS).convert('RGBA')
    master.save(out / 'fnradio-master-2048.png')

    plan = {
        'icon_0.png':      (512, 0),
        'icon_64.png':     (64, 80),
        'icon_128.png':    (128, 55),
        'icon_256.png':    (256, 0),
        'icon_512.png':    (512, 0),
        'icon_0_256.png':  (256, 0),
        'ICON.PNG':        (512, 0),
        'ICON_256.PNG':    (512, 0),
    }
    for name, (size, usp) in plan.items():
        render_slot(master, size, usp).save(out / name)
        print(f'{name:16s} {size}x{size} unsharp={usp}')

    md5 = hashlib.md5(open(out / 'icon_0.png', 'rb').read()).hexdigest()
    print('icon_0 md5 =', md5)


if __name__ == '__main__':
    main()
