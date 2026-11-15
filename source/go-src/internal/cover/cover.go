// Package cover 实现封面渲染（火焰/广播塔/流派图标/圆形国旗），SVG 渲染用 gosvg。
package cover

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"image"
	"image/png"
	"sync"

	"github.com/Blue-Mink/gosvg"
	"golang.org/x/image/draw"
)

const (
	size      = 512
	iconRatio = 0.56 // 线条图标占画布比例
	flagRatio = 0.66 // 圆形国旗占画布比例
)

//go:embed assets/flame.png
var flamePNG []byte

//go:embed assets/tower.png
var towerPNG []byte

//go:embed assets/tag_icons.json
var tagIconsJSON []byte

var (
	tagIcons    map[string]string
	tagFallback string
	loadOnce    sync.Once
)

func loadTags() {
	loadOnce.Do(func() {
		var data struct {
			Fallback string            `json:"fallback"`
			Icons    map[string]string `json:"icons"`
		}
		if json.Unmarshal(tagIconsJSON, &data) == nil {
			tagIcons = data.Icons
			tagFallback = data.Fallback
		} else {
			tagIcons = map[string]string{}
		}
	})
}

// decodePNG 解码 PNG 字节。
func decodePNG(b []byte) (image.Image, error) {
	img, err := png.Decode(bytes.NewReader(b))
	return img, err
}

// encodePNG 编码 PNG 字节。
func encodePNG(img image.Image) []byte {
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

// pasteCentered 把图标缩放到 ratio 比例，居中贴到透明 size 画布，返回 PNG 字节。
func pasteCentered(icon image.Image, ratio float64) []byte {
	canvas := image.NewNRGBA(image.Rect(0, 0, size, size))
	w := int(float64(size) * ratio)
	if w < 1 {
		w = 1
	}
	scaled := image.NewNRGBA(image.Rect(0, 0, w, w))
	draw.CatmullRom.Scale(scaled, scaled.Bounds(), icon, icon.Bounds(), draw.Over, nil)
	off := (size - w) / 2
	draw.Draw(canvas, image.Rect(off, off, off+w, off+w), scaled, image.Point{}, draw.Over)
	return encodePNG(canvas)
}

// HotCoverPNG 主歌单火焰图标。
func HotCoverPNG() []byte {
	if img, err := decodePNG(flamePNG); err == nil {
		return pasteCentered(img, iconRatio)
	}
	return nil
}

// DefaultCoverPNG 无台标默认广播塔图标。
func DefaultCoverPNG() []byte {
	if img, err := decodePNG(towerPNG); err == nil {
		return pasteCentered(img, iconRatio)
	}
	return nil
}

// renderSVG gosvg 渲染 SVG 到 size×size PNG 字节。
func renderSVG(svg []byte) []byte {
	img, err := gosvg.Render(svg, size)
	if err != nil || img == nil {
		return nil
	}
	return encodePNG(img)
}

// TagIcon 返回标签分类的 SVG 图标源（供前端分类卡片直接内联渲染，与飞牛音乐歌单封面同源）。
func TagIcon(tag string) string {
	loadTags()
	svg := tagIcons[tag]
	if svg == "" {
		svg = tagFallback
	}
	return svg
}

// TagCoverPNG 标签分类歌单封面（SVG 懒渲染 + 缓存）。
var tagCache sync.Map // tag -> []byte

func TagCoverPNG(tag string) []byte {
	if v, ok := tagCache.Load(tag); ok {
		return v.([]byte)
	}
	loadTags()
	svg := tagIcons[tag]
	if svg == "" {
		svg = tagFallback
	}
	var out []byte
	if img, err := gosvg.Render([]byte(svg), size); err == nil && img != nil {
		out = pasteCentered(img, iconRatio)
	}
	if len(out) == 0 {
		out = DefaultCoverPNG()
	}
	tagCache.Store(tag, out)
	return out
}

// RenderFlagSVG circle-flags SVG → size×size PNG（透明底圆形国旗）。
func RenderFlagSVG(svg []byte) []byte {
	return renderSVG(svg)
}

// FlagCoverPNG 国家歌单封面：透明底 + 圆形国旗（flagPNG 已渲染）。
func FlagCoverPNG(flagPNG []byte) []byte {
	if img, err := decodePNG(flagPNG); err == nil {
		return pasteCentered(img, flagRatio)
	}
	return DefaultCoverPNG()
}
