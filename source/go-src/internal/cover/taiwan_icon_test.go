package cover

import (
	"bytes"
	"testing"
)

// TestTaiwanIconRenders 验证「台湾」阿里山图标能被 gosvg 正常渲染（不是回退默认封面）。
func TestTaiwanIconRenders(t *testing.T) {
	svg := CNGroupIcon("台湾")
	if svg == "" {
		t.Fatal("CNGroupIcon(台湾) 空")
	}
	def := DefaultCoverPNG()
	got := CNGroupCoverPNG("台湾")
	if len(got) == 0 {
		t.Fatal("CNGroupCoverPNG(台湾) 空")
	}
	if bytes.Equal(got, def) {
		t.Fatal("台湾图标渲染回退到默认封面（gosvg 可能不支持该 SVG）")
	}
	// 与另一个分组图标不同（证明确实按名取了不同图标）
	other := CNGroupCoverPNG("港澳台")
	if bytes.Equal(got, other) {
		t.Fatal("台湾图标与港澳台图标相同，疑似取错")
	}
}
