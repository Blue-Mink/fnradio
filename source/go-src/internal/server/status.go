package server

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/Blue-Mink/fnradio/internal/core"
)

// handleStatus 返回中继状态（/gr-status）。
func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(s.rl.StatusSnapshot())
}

// handleConn 批量查询流 URL host 连通状态（/gr-conn，POST {"urls":[...]}）。
// 返回 {host: ok|unstable|fail|pending}。
func (s *Server) handleConn(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "method not allowed"})
		return
	}
	var body struct {
		URLs []string `json:"urls"`
	}
	body.URLs = make([]string, 0, 64)
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "bad body"})
		return
	}
	_ = json.NewEncoder(w).Encode(s.rl.ConnStatuses(body.URLs))
}

// handleCats 返回首页分组分类（/gr-cats）：多组流派 + 年代/国家/语言。
func (s *Server) handleCats(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(s.rl.HomeCategories())
}

// handleSources 返回电台数据源地址清单（/gr-sources）。
func (s *Server) handleSources(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]any{"sources": core.RadioSources})
}
