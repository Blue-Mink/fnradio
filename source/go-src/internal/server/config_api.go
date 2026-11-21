package server

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

// handleSources 返回电台数据源地址清单（/gr-sources）。
// 优先读在线清单（仓库 sources.json），失败回退缓存/内置默认。
// sources = 世界之声(radio-browser) 镜像；cn_sources = 中国电台社区合集源（只读展示）。
func (s *Server) handleSources(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	srcs, origin := s.cfg.LoadSources(ctx)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"sources":    srcs.Radio,
		"cn_sources": srcs.CN,
		"origin":     string(origin),
	})
}

// handleVersion 返回版本/更新/使用说明信息（/gr-version）。
// 读仓库 version.json；供「应用内更新检测」与「使用说明页」共用。
func (s *Server) handleVersion(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	v, origin := s.cfg.LoadVersion(ctx)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"version":   v.Version,
		"changelog": v.Changelog,
		"notes":     v.Notes,
		"origin":    string(origin),
	})
}
