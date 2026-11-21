package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Blue-Mink/fnradio/internal/configsrc"
	"github.com/Blue-Mink/fnradio/internal/core"
)

func mockRaw(t *testing.T, bodies map[string]string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		// 取路径最后一段
		seg := r.URL.Path
		for i := len(seg) - 1; i >= 0; i-- {
			if seg[i] == '/' {
				seg = seg[i+1:]
				break
			}
		}
		_, _ = w.Write([]byte(bodies[seg]))
	}))
}

func newTestServer(base, cache string) *Server {
	return &Server{
		cfg: &configsrc.Client{
			RawBase:  base + "/raw/branch/main/",
			CacheDir: cache,
			TTL:      time.Hour,
			Fallback: configsrc.Sources{Radio: append([]string{}, core.RadioSources...), CN: core.CNSourceList()},
		},
	}
}

func TestGrSourcesEndToEnd(t *testing.T) {
	body := `{"sources":["mirrorA.example","mirrorB.example"],"cn_sources":["cnA.example"]}`
	srv := mockRaw(t, map[string]string{"sources.json": body})
	defer srv.Close()
	s := newTestServer(srv.URL, t.TempDir())

	rec := httptest.NewRecorder()
	s.handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/gr-sources", nil))
	var got struct {
		Sources   []string `json:"sources"`
		CNSources []string `json:"cn_sources"`
		Origin    string   `json:"origin"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("bad json: %v / %s", err, rec.Body.String())
	}
	if rec.Code != 200 || got.Origin != "remote" || len(got.Sources) != 2 || got.Sources[0] != "mirrorA.example" {
		t.Fatalf("gr-sources failed: code=%d got=%+v", rec.Code, got)
	}
}

func TestGrVersionEndToEnd(t *testing.T) {
	body := `{"version":"9.9.9","changelog":"新增镜像","notes":"左滑收藏"}`
	srv := mockRaw(t, map[string]string{"version.json": body})
	defer srv.Close()
	s := newTestServer(srv.URL, t.TempDir())

	rec := httptest.NewRecorder()
	s.handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/gr-version", nil))
	var got struct {
		Version   string `json:"version"`
		Changelog string `json:"changelog"`
		Notes     string `json:"notes"`
		Origin    string `json:"origin"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Version != "9.9.9" || got.Changelog != "新增镜像" || got.Origin != "remote" {
		t.Fatalf("gr-version failed: %+v", got)
	}
}

func TestGrSourcesFallbackWhenRemoteDown(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	s := newTestServer(srv.URL, t.TempDir())
	rec := httptest.NewRecorder()
	s.handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/gr-sources", nil))
	var got struct {
		Sources []string `json:"sources"`
		Origin  string   `json:"origin"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Origin != "default" || len(got.Sources) == 0 {
		t.Fatalf("expected built-in default fallback: %+v", got)
	}
}
