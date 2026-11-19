package server

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"

	"github.com/Blue-Mink/fnradio/internal/core"
	"github.com/Blue-Mink/fnradio/internal/cover"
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

// handleConnRefresh POST /gr-conn/refresh：清空连通性缓存并立即全量重测。
func (s *Server) handleConnRefresh(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "method not allowed"})
		return
	}
	go s.rl.RefreshConn()
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
}

// handleConnAuto GET 查自动监测开关；POST {"enabled":bool} 开关（持久化）。
func (s *Server) handleConnAuto(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	switch r.Method {
	case http.MethodGet:
		_ = json.NewEncoder(w).Encode(map[string]any{"enabled": s.rl.ConnAuto()})
	case http.MethodPost:
		var body struct {
			Enabled *bool `json:"enabled"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil || body.Enabled == nil {
			writeErr(w, http.StatusBadRequest, "请求体无法解析")
			return
		}
		if err := s.rl.SetConnAuto(*body.Enabled); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "enabled": s.rl.ConnAuto()})
	default:
		w.Header().Set("Allow", "GET, POST")
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// handleCats 返回首页分组分类（/gr-cats）：多组流派 + 年代/国家/语言。
func (s *Server) handleCats(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(s.rl.HomeCategories())
}

// handleSources 返回电台数据源地址清单（/gr-sources）。
// sources = 世界之声(radio-browser) 镜像；cn_sources = 中国电台社区合集源（只读展示）。
func (s *Server) handleSources(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"sources":    core.RadioSources,
		"cn_sources": core.CNSourceList(),
	})
}

// handleCN 中国电台分组（/gr-cn）：
//
//	GET ?group=<name>&limit=N  → 指定组的电台数组（radio-browser station 形态）
//	GET ?counts=1              → {counts:{组名:台数}, order:[组名顺序]}
func (s *Server) handleCN(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	q := r.URL.Query()
	if q.Get("counts") != "" {
		counts := core.CNGroupCounts()
		// 每组图标：真实台标元素/拼音徽章（与语言/年代徽章同源），随元数据一次下发。
		icons := make(map[string]string, len(counts))
		for name := range counts {
			icons[name] = cover.CNGroupIcon(name)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"counts": core.CNGroupCounts(),
			"order":  core.CNGroupOrder,
			"icons":  icons,
		})
		return
	}
	group := q.Get("group")
	limit := 0
	if n, err := strconv.Atoi(q.Get("limit")); err == nil && n > 0 {
		limit = n
	}
	sts := core.CNStationsByGroup(group, limit)
	if sts == nil {
		sts = []map[string]any{}
	}
	_ = json.NewEncoder(w).Encode(sts)
}
