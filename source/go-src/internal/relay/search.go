package relay

import (
	"encoding/json"
	"net/http"

	"github.com/Blue-Mink/fnradio/internal/core"
)

// handleSearchTrack 搜索：透传官方 + 合并电台结果。
func (r *Relay) handleSearchTrack(w http.ResponseWriter, req *http.Request) {
	q := req.URL.Query()
	keyword := firstNonEmpty(q.Get("keyword"), q.Get("q"), q.Get("query"))
	raw, status, hdr := r.forwardRaw(req)
	if keyword == "" || status != http.StatusOK {
		copyHeaders(w.Header(), hdr)
		w.Header().Del("Content-Length")
		w.WriteHeader(status)
		_, _ = w.Write(raw)
		return
	}
	var upstream map[string]any
	if json.Unmarshal(raw, &upstream) != nil || upstream["code"] == nil {
		copyHeaders(w.Header(), hdr)
		w.Header().Del("Content-Length")
		w.WriteHeader(status)
		_, _ = w.Write(raw)
		return
	}
	if code, _ := upstream["code"].(float64); code != 0 {
		copyHeaders(w.Header(), hdr)
		w.Header().Del("Content-Length")
		w.WriteHeader(status)
		_, _ = w.Write(raw)
		return
	}
	data, _ := upstream["data"].(map[string]any)
	if data == nil {
		data = map[string]any{}
		upstream["data"] = data
	}
	lst, _ := data["list"].([]any)
	if lst == nil {
		lst = toAnyList(data["items"])
		if lst == nil {
			lst = toAnyList(data["tracks"])
		}
		if lst == nil {
			lst = toAnyList(data["records"])
		}
		if lst == nil {
			lst = []any{}
		}
		data["list"] = lst
	}

	// 合并电台（去重：同名同艺术家跳过）
	existing := map[string]bool{}
	for _, t := range lst {
		if m, ok := t.(map[string]any); ok {
			existing[core.AsStr(m["title"])+"|"+core.AsStr(m["artist"])] = true
		}
	}
	stations := core.SearchStations(keyword, 20)
	for _, st := range stations {
		r.mu.Lock()
		r.stations[core.AsStr(st["stationuuid"])] = st
		r.mu.Unlock()
	}
	radioTracks := core.SearchToTracks(stations)
	added := 0
	for _, t := range radioTracks {
		key := core.AsStr(t["title"]) + "|" + core.AsStr(t["artist"])
		if existing[key] {
			continue
		}
		lst = append(lst, t)
		added++
	}
	data["list"] = lst
	if total, ok := data["total"].(float64); ok {
		data["total"] = total + float64(added)
	}
	writeJSON(w, http.StatusOK, upstream)
}
