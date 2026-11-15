package cover

import (
	"bytes"
	"image/png"
	"testing"
)

func TestHotCover(t *testing.T) {
	b := HotCoverPNG()
	if len(b) == 0 {
		t.Fatal("hot cover empty")
	}
	if _, err := png.Decode(bytes.NewReader(b)); err != nil {
		t.Fatalf("hot cover not valid PNG: %v", err)
	}
}

func TestDefaultCover(t *testing.T) {
	if len(DefaultCoverPNG()) == 0 {
		t.Fatal("default cover empty")
	}
}

func TestTagCover(t *testing.T) {
	// 年代唱片（text）+ 流派（lucide stroke）都要能渲染
	for _, tag := range []string{"jazz", "rock", "80s", "unknown-tag"} {
		b := TagCoverPNG(tag)
		if len(b) == 0 {
			t.Fatalf("tag cover %q empty", tag)
		}
		if _, err := png.Decode(bytes.NewReader(b)); err != nil {
			t.Fatalf("tag cover %q not valid PNG: %v", tag, err)
		}
	}
}

func TestRenderFlagSVG(t *testing.T) {
	// circle-flags cn.svg 特征：mask 裁圆 + path
	cn := []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512">
  <defs><clipPath id="c"><circle cx="256" cy="256" r="256"/></clipPath></defs>
  <rect width="512" height="512" fill="#de2910" clip-path="url(#c)"/>
</svg>`)
	b := RenderFlagSVG(cn)
	if len(b) == 0 {
		t.Fatal("flag render empty")
	}
	if _, err := png.Decode(bytes.NewReader(b)); err != nil {
		t.Fatalf("flag not valid PNG: %v", err)
	}
}
