package server

import (
	"net/http"
	"sync"
	"time"

	"github.com/Blue-Mink/fnradio/internal/core"
)

// rbCache 内存缓存（10 分钟 TTL）。
type rbCache struct {
	mu    sync.Mutex
	items map[string]rbEntry
}

type rbEntry struct {
	body   []byte
	status int
	expiry time.Time
}

var rbCacheInst = &rbCache{items: map[string]rbEntry{}}

const rbTTL = 10 * time.Minute

// handleRB 反代 radio-browser（/rb/json/... → /json/...），10 分钟缓存。
func (s *Server) handleRB(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	path := r.URL.Path
	if path == "" || path == "/" {
		path = "/json/stats"
	}
	cacheKey := path + "?" + r.URL.RawQuery

	// 命中缓存
	rbCacheInst.mu.Lock()
	if e, ok := rbCacheInst.items[cacheKey]; ok && time.Now().Before(e.expiry) {
		body, status := e.body, e.status
		rbCacheInst.mu.Unlock()
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("X-GR-Accel", "api")
		w.Header().Set("Cache-Control", "public, max-age=60")
		w.WriteHeader(status)
		_, _ = w.Write(body)
		return
	}
	rbCacheInst.mu.Unlock()

	body, status, ok := core.ProxyGet(path, r.URL.Query())
	if !ok {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(`[]`))
		return
	}

	rbCacheInst.mu.Lock()
	rbCacheInst.items[cacheKey] = rbEntry{body: body, status: status, expiry: time.Now().Add(rbTTL)}
	rbCacheInst.mu.Unlock()

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-GR-Accel", "api")
	w.Header().Set("Cache-Control", "public, max-age=60")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}
