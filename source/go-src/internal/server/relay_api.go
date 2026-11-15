package server

// 中继开关 API（/gr-relay）：GET 查状态，POST 开关（同步到飞牛音乐）。

import (
	"encoding/json"
	"net/http"
)

// handleRelay 处理 /gr-relay。
// GET  → {"enabled":bool}；POST {"enabled":bool} → 开关并返回最新状态。
func (s *Server) handleRelay(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	switch r.Method {
	case http.MethodGet:
		_ = json.NewEncoder(w).Encode(map[string]any{"enabled": s.rl.RelayEnabled()})
	case http.MethodPost:
		var body struct {
			Enabled *bool `json:"enabled"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Enabled == nil {
			writeErr(w, http.StatusBadRequest, "请求体无法解析")
			return
		}
		if err := s.rl.SetRelayEnabled(*body.Enabled); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "enabled": s.rl.RelayEnabled()})
	default:
		w.Header().Set("Allow", "GET, POST")
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}
