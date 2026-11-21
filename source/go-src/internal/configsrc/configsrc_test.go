package configsrc

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

var (
	remoteSources = Sources{
		Radio: []string{"de1.api.radio-browser.info", "new-mirror.example.org"},
		CN:    []string{"new-cn.example.org/list"},
	}
	fallbackSources = Sources{
		Radio: []string{"fallback.example.org"},
		CN:    []string{"fallback-cn.example.org"},
	}
	remoteVersion = VersionDoc{Version: "9.9.9", Changelog: "新增源", Notes: "手势说明"}
)

// newMockRemote 起一个模拟 Gitea 裸文件服务，可控状态码。
func newMockRemote(t *testing.T, status map[string]int, bodies map[string]string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := filepath.Base(r.URL.Path)
		if status[name] != 0 {
			w.WriteHeader(status[name])
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(bodies[name]))
	}))
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func newClient(base, cache string) *Client {
	return &Client{
		RawBase:  base + "/raw/branch/main/",
		CacheDir: cache,
		TTL:      time.Hour,
		HTTP:     &http.Client{Timeout: 2 * time.Second},
		Fallback: fallbackSources,
	}
}

func TestLoadSourcesRemote(t *testing.T) {
	srv := newMockRemote(t, nil, map[string]string{"sources.json": mustJSON(t, remoteSources)})
	defer srv.Close()
	cache := t.TempDir()
	got, src := newClient(srv.URL, cache).LoadSources(context.Background())
	if src != FromRemote {
		t.Fatalf("source=%v want remote", src)
	}
	if len(got.Radio) != 2 || got.Radio[1] != "new-mirror.example.org" {
		t.Fatalf("got=%+v", got)
	}
	if _, err := os.Stat(filepath.Join(cache, "fnradio-sources.cache.json")); err != nil {
		t.Fatalf("cache not written: %v", err)
	}
}

func TestCacheHit(t *testing.T) {
	srv := newMockRemote(t, nil, map[string]string{"sources.json": mustJSON(t, remoteSources)})
	defer srv.Close()
	cache := t.TempDir()
	c := newClient(srv.URL, cache)
	if _, src := c.LoadSources(context.Background()); src != FromRemote {
		t.Fatalf("first source=%v", src)
	}
	// 远端换坏数据：缓存未过期应直接命中缓存，不再取远端
	bad := newMockRemote(t, nil, map[string]string{"sources.json": "{bad"})
	defer bad.Close()
	c.RawBase = bad.URL + "/raw/branch/main/"
	got, src := c.LoadSources(context.Background())
	if src != FromCache || got.Radio[0] != "de1.api.radio-browser.info" {
		t.Fatalf("cache hit failed: src=%v got=%+v", src, got)
	}
}

func TestRemoteDownFallsBackToCache(t *testing.T) {
	good := newMockRemote(t, nil, map[string]string{"sources.json": mustJSON(t, remoteSources)})
	defer good.Close()
	cache := t.TempDir()
	c := newClient(good.URL, cache)
	c.LoadSources(context.Background())
	// 过期缓存：强制 TTL <=0? 这里用负 TTL 让缓存视为过期，仍应回退到它
	c.TTL = -time.Second
	// 远端断开
	bad := newMockRemote(t, map[string]int{"sources.json": 500}, nil)
	defer bad.Close()
	c.RawBase = bad.URL + "/raw/branch/main/"
	got, src := c.LoadSources(context.Background())
	if src != FromCache || len(got.Radio) != 2 {
		t.Fatalf("fallback to stale cache failed: src=%v got=%+v", src, got)
	}
}

func TestNoCacheFallsBackToDefault(t *testing.T) {
	bad := newMockRemote(t, map[string]int{"sources.json": 404}, nil)
	defer bad.Close()
	got, src := newClient(bad.URL, t.TempDir()).LoadSources(context.Background())
	if src != FromDefault || got.Radio[0] != "fallback.example.org" {
		t.Fatalf("fallback to default failed: src=%v got=%+v", src, got)
	}
}

func TestBadJSONRejected(t *testing.T) {
	srv := newMockRemote(t, nil, map[string]string{
		"sources.json":  `{"sources":[""],"cn_sources":[]}`, // 空字符串 → 无效
		"version.json":  `{broken`,
	})
	defer srv.Close()
	c := newClient(srv.URL, t.TempDir())
	_, ssrc := c.LoadSources(context.Background())
	if ssrc != FromDefault {
		t.Fatalf("invalid sources should fall back to default, got %v", ssrc)
	}
	_, vsrc := c.LoadVersion(context.Background())
	if vsrc != FromDefault {
		t.Fatalf("broken version should fall back to default, got %v", vsrc)
	}
}

func TestLoadVersionRemoteAndCache(t *testing.T) {
	srv := newMockRemote(t, nil, map[string]string{"version.json": mustJSON(t, remoteVersion)})
	defer srv.Close()
	cache := t.TempDir()
	c := newClient(srv.URL, cache)
	v, src := c.LoadVersion(context.Background())
	if src != FromRemote || v.Version != "9.9.9" || v.Changelog != "新增源" {
		t.Fatalf("version remote failed: src=%v v=%+v", src, v)
	}
	v2, src2 := c.LoadVersion(context.Background())
	if src2 != FromCache || v2.Version != "9.9.9" {
		t.Fatalf("version cache failed: src=%v v=%+v", src2, v2)
	}
}
