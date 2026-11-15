package relay

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestStreamOnceOK(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		_, _ = w.Write([]byte("STREAMDATA"))
	}))
	defer up.Close()

	r := &Relay{}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/music/api/v1/track/stream?guid=x", nil)
	if !r.streamOnce(rec, req, up.URL, streamClient, true) {
		t.Fatalf("expected streamOnce true")
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d", rec.Code)
	}
	if rec.Body.String() != "STREAMDATA" {
		t.Fatalf("body=%q", rec.Body.String())
	}
}

func TestStreamOnceFail4xx(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusNotFound)
	}))
	defer up.Close()

	r := &Relay{}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/x", nil)
	if r.streamOnce(rec, req, up.URL, streamClient, true) {
		t.Fatalf("expected false on 404")
	}
}

func TestStreamOnceFailConnRefused(t *testing.T) {
	r := &Relay{}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/x", nil)
	if r.streamOnce(rec, req, "http://127.0.0.1:1/s", streamClient, true) {
		t.Fatalf("expected false on conn refused")
	}
}

// mockHTTPProxy 返回一个极简 HTTP 代理：对任意 http:// 目标返回 200 + 固定 body。
func mockHTTPProxy(body string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		_, _ = w.Write([]byte(body))
	}))
}

func TestProxyLiveStreamProxyFallback(t *testing.T) {
	proxy := mockHTTPProxy("VIAPROXY")
	defer proxy.Close()

	r := New(Options{StreamProxy: proxy.URL})
	if r.currentProxyClient() == nil {
		t.Fatalf("expected proxy client built")
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/x", nil)
	// 直连 127.0.0.1:1 必拒连 → 走代理 → 200
	r.proxyLiveStream(rec, req, "http://127.0.0.1:1/s")
	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d (want 200 via proxy)", rec.Code)
	}
	if rec.Body.String() != "VIAPROXY" {
		t.Fatalf("body=%q", rec.Body.String())
	}
}

func TestProxyLiveStreamNoProxy302(t *testing.T) {
	r := New(Options{})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/x", nil)
	r.proxyLiveStream(rec, req, "http://127.0.0.1:1/s")
	if rec.Code != http.StatusFound {
		t.Fatalf("code=%d (want 302)", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "http://127.0.0.1:1/s" {
		t.Fatalf("location=%q", loc)
	}
}
