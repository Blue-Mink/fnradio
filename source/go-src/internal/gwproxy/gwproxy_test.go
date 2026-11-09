package gwproxy

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestHandlerPreservesEscapedSlashes 剥前缀必须保留 %2F 等转义：
// imgproxy 参数 https:// 解码后含双斜杠，转发到后端若 %2F 退化成字面 /，
// 后端 ServeMux 会 cleanPath 折叠并 307 → 封面图标加载失败。
func TestHandlerPreservesEscapedSlashes(t *testing.T) {
	var gotRaw, gotPath string
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotRaw = r.URL.EscapedPath()
		gotPath = r.URL.Path
		w.WriteHeader(http.StatusOK)
	}))
	defer backend.Close()

	p := New("/app/gr", strings.TrimPrefix(backend.URL, "http://"))
	srv := httptest.NewServer(p.Handler())
	defer srv.Close()

	target := "/app/gr/imgproxy/https%3A%2F%2Farmisa.it%2Ffavicon.png"
	resp, err := http.Get(srv.URL + target)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	resp.Body.Close()

	if gotRaw != "/imgproxy/https%3A%2F%2Farmisa.it%2Ffavicon.png" {
		t.Fatalf("RawPath not preserved: %q", gotRaw)
	}
	if gotPath != "/imgproxy/https://armisa.it/favicon.png" {
		t.Fatalf("Path unexpected: %q", gotPath)
	}
}

// TestHandlerPlainPath 普通路径（无转义）不受影响。
func TestHandlerPlainPath(t *testing.T) {
	var gotPath string
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.WriteHeader(http.StatusOK)
	}))
	defer backend.Close()

	p := New("/app/gr", strings.TrimPrefix(backend.URL, "http://"))
	srv := httptest.NewServer(p.Handler())
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/app/gr/js/api.js")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	resp.Body.Close()
	if gotPath != "/js/api.js" {
		t.Fatalf("Path unexpected: %q", gotPath)
	}
}
