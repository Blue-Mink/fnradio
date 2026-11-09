package relay

import (
	"net/http"
	"strings"

	"github.com/Blue-Mink/fnradio/internal/core"
)

// handleMetadata 在线电台 metadata。
// 飞牛音乐播放器在发 track/stream 之前，先对播放队列每首歌调 track/metadata 判定「是否可播放」；
// 透传官方会对电台 guid 返回 100005 resource not found，导致播放器直接放弃（不发 stream）。
// 这里对电台 guid 返回有效的 audioSpec + track，让播放器继续走 stream。
func (r *Relay) handleMetadata(w http.ResponseWriter, req *http.Request) {
	q := req.URL.Query()
	rawGUID := firstNonEmpty(q.Get("guid"), q.Get("id"), q.Get("trackId"))
	if rawGUID == "" {
		p := strings.TrimPrefix(req.URL.Path, "/music/api/v1/track/metadata")
		rawGUID = strings.Trim(p, "/")
	}
	r.loadStationOverrides()
	realGUID := core.ResolveGUID(rawGUID, r.knownSids())
	if !strings.HasPrefix(realGUID, "online:radio:") {
		r.forward(w, req)
		return
	}
	sid := strings.TrimPrefix(realGUID, "online:radio:")
	r.mu.Lock()
	station := r.stations[sid]
	r.mu.Unlock()
	if station == nil {
		station = core.StationByUUID(sid)
		if station != nil {
			r.mu.Lock()
			r.stations[sid] = station
			r.mu.Unlock()
		}
	}
	if station == nil {
		r.forward(w, req)
		return
	}
	track := core.StationToTrack(station)
	writeJSON(w, http.StatusOK, map[string]any{
		"code": 0, "msg": "",
		"data": map[string]any{
			"audioSpec": track["audioSpec"],
			"track":     track,
		},
	})
}
