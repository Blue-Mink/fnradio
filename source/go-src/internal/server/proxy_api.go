package server

// 科学加速代理 API（/gr-proxy）：查询 / 配置 / 测试。

import (
	"encoding/json"
	"net/http"

	"github.com/Blue-Mink/fnradio/internal/relay"
)

// handleProxy GET=查状态，POST=配置（热更新 + 持久化）。
func (s *Server) handleProxy(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	switch r.Method {
	case http.MethodGet:
		_ = json.NewEncoder(w).Encode(s.rl.ProxyInfo())
	case http.MethodPost:
		var body struct {
			URL     string `json:"url"`
			Enabled *bool  `json:"enabled"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeErr(w, http.StatusBadRequest, "请求体无法解析")
			return
		}
		enabled := body.Enabled != nil && *body.Enabled
		if err := s.rl.ConfigureProxy(body.URL, enabled); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "proxy": s.rl.ProxyInfo()})
	default:
		w.Header().Set("Allow", "GET, POST")
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// handleProxyTest POST /gr-proxy/test：仅测试不落盘。
func (s *Server) handleProxyTest(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var body struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体无法解析")
		return
	}
	ms, err := relay.TestProxyURL(body.URL)
	if err != nil {
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": err.Error()})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "ms": ms})
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": msg})
}
