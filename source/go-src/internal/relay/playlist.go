package relay

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/Blue-Mink/fnradio/internal/core"
	"github.com/Blue-Mink/fnradio/internal/cover"
)

// playlistVO 播放列表卡片/详情 VO。
func playlistVO(guid, name string, count int, coverID string) map[string]any {
	return map[string]any{
		"guid":       guid,
		"name":       name,
		"coverId":    coverID,
		"coverUrl":   "/music/api/v1/static/cover?coverId=" + url.QueryEscape(coverID),
		"trackCount": count,
		"albumCount": 0,
	}
}

func findTag(tags []map[string]any, name string) map[string]any {
	for _, t := range tags {
		if core.AsStr(t["name"]) == name {
			return t
		}
	}
	return nil
}

func pinnedZh(en string) string {
	for _, pt := range PinnedTags {
		if pt.En == en {
			return pt.Zh
		}
	}
	return en
}

// decadeZh 年代标签中文化（"80s" -> "80 年代"）。
func decadeZh(name string) string {
	n := strings.TrimSuffix(strings.TrimSpace(name), "s")
	return n + " 年代"
}

// Categories 返回按飞牛音乐排序的标签分类（name/label/count），供首页分类卡片使用。
// 顺序与 _virtual_playlist_vos 注入到飞牛音乐「世界之声」歌单的分类卡片完全一致。
func (r *Relay) Categories() []map[string]any {
	tags := r.getTags()
	out := make([]map[string]any, 0, len(tags))
	for _, t := range tags {
		name := strings.TrimSpace(core.AsStr(t["name"]))
		if name == "" {
			continue
		}
		out = append(out, map[string]any{
			"name":  name,
			"label": pinnedZh(name),
			"count": core.AsInt(t["stationcount"]),
			"icon":  cover.TagIcon(name),
		})
	}
	return out
}

// HomeCategories 返回首页分组分类（流派/年龄/国家/语言），供新版首页多分组渲染。
func (r *Relay) HomeCategories() map[string]any {
	genres := make([]map[string]any, 0)
	for _, t := range r.getTags() {
		name := strings.TrimSpace(core.AsStr(t["name"]))
		if name == "" {
			continue
		}
		genres = append(genres, map[string]any{
			"name": name, "label": pinnedZh(name),
			"count": core.AsInt(t["stationcount"]), "icon": cover.TagIcon(name),
		})
	}

	decades := make([]map[string]any, 0)
	for _, d := range r.getDecades() {
		name := strings.TrimSpace(core.AsStr(d["name"]))
		if name == "" {
			continue
		}
		decades = append(decades, map[string]any{
			"name": name, "label": decadeZh(name),
			"count": core.AsInt(d["stationcount"]), "icon": cover.TagIcon(name),
		})
	}

	countries := make([]map[string]any, 0)
	for _, c := range r.getCountries() {
		cc := strings.TrimSpace(core.AsStr(c["iso_3166_1"]))
		if cc == "" {
			continue
		}
		countries = append(countries, map[string]any{
			"code": cc, "name": core.AsStr(c["name"]),
			"label": core.CountryLabel(core.AsStr(c["name"])),
			"count": core.AsInt(c["stationcount"]),
		})
	}

	languages := make([]map[string]any, 0)
	for _, l := range r.getLanguages() {
		name := strings.TrimSpace(core.AsStr(l["name"]))
		if name == "" {
			continue
		}
		languages = append(languages, map[string]any{
			"name": name, "label": core.LanguageLabel(name),
			"count": core.AsInt(l["stationcount"]),
		})
	}

	return map[string]any{
		"genres":    genres,
		"decades":   decades,
		"countries": countries,
		"languages": languages,
	}
}

func (r *Relay) tagPlaylistVO(tag string) map[string]any {
	label := pinnedZh(tag)
	name := VirtualPlaylistName + " · " + label
	cnt := 0
	if t := findTag(r.tags, tag); t != nil {
		cnt = core.AsInt(t["stationcount"])
	}
	return playlistVO(TagGUIDPrefix+tag, name, cnt, TagCoverID+"-"+tag)
}

func (r *Relay) virtualPlaylistVO() map[string]any {
	return playlistVO(VirtualPlaylistGUID, HotPlaylistName, r.radioCount, HotCoverID)
}

func (r *Relay) countryPlaylistVO(cc string) map[string]any {
	var c map[string]any
	for _, x := range r.countries {
		if strings.EqualFold(core.AsStr(x["iso_3166_1"]), cc) {
			c = x
			break
		}
	}
	name := VirtualPlaylistName
	if c != nil {
		name = VirtualPlaylistName + " · " + core.CountryLabel(core.AsStr(c["name"]))
	}
	cnt := 0
	if c != nil {
		cnt = core.AsInt(c["stationcount"])
	}
	return playlistVO(CountryGUIDPrefix+cc, name, cnt, FlagCoverPrefix+cc)
}

// virtualPlaylistVOs 全部虚拟歌单卡片。
func (r *Relay) virtualPlaylistVOs() []map[string]any {
	vos := []map[string]any{r.virtualPlaylistVO()}
	for _, t := range r.tags {
		tag := strings.TrimSpace(core.AsStr(t["name"]))
		if tag == "" {
			continue
		}
		vos = append(vos, r.tagPlaylistVO(tag))
	}
	for _, c := range r.countries {
		cc := strings.TrimSpace(core.AsStr(c["iso_3166_1"]))
		if cc == "" {
			continue
		}
		vos = append(vos, r.countryPlaylistVO(cc))
	}
	return vos
}

// handlePlaylistList 歌单列表：透传官方 + 注入虚拟歌单。
func (r *Relay) handlePlaylistList(w http.ResponseWriter, req *http.Request) {
	if len(r.countries) == 0 {
		_ = r.getCountries()
	}
	if len(r.tags) == 0 {
		_ = r.getTags()
	}
	raw, status, hdr := r.forwardRaw(req)
	var upstream map[string]any
	if json.Unmarshal(raw, &upstream) != nil || upstream["code"] == nil {
		// 非 JSON 或非 code 结构：原样返回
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
			lst = toAnyList(data["playlists"])
		}
		if lst == nil {
			lst = []any{}
		}
		data["list"] = lst
	}
	// 幂等：已注入过就不重复
	for _, x := range lst {
		if m, ok := x.(map[string]any); ok {
			g := core.AsStr(m["guid"])
			if g == VirtualPlaylistGUID || strings.HasPrefix(g, CountryGUIDPrefix) {
				copyHeaders(w.Header(), hdr)
				w.Header().Del("Content-Length")
				w.WriteHeader(status)
				_, _ = w.Write(raw)
				return
			}
		}
	}
	added := r.virtualPlaylistVOs()
	for _, v := range added {
		lst = append(lst, v)
	}
	data["list"] = lst
	if total, ok := data["total"].(float64); ok {
		data["total"] = total + float64(len(added))
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, upstream)
}

func toAnyList(v any) []any {
	if arr, ok := v.([]any); ok {
		return arr
	}
	return nil
}

// handlePlaylistDetail 歌单详情：命中虚拟歌单返回 VO，否则透传。
func (r *Relay) handlePlaylistDetail(w http.ResponseWriter, req *http.Request) {
	q := req.URL.Query()
	guid := firstNonEmpty(q.Get("guid"), q.Get("playlistGUID"), q.Get("playlistId"))
	switch {
	case guid == VirtualPlaylistGUID:
		writeJSON(w, http.StatusOK, map[string]any{"code": 0, "msg": "", "data": r.virtualPlaylistVO()})
	case strings.HasPrefix(guid, TagGUIDPrefix):
		writeJSON(w, http.StatusOK, map[string]any{"code": 0, "msg": "", "data": r.tagPlaylistVO(strings.TrimPrefix(guid, TagGUIDPrefix))})
	case strings.HasPrefix(guid, CountryGUIDPrefix):
		writeJSON(w, http.StatusOK, map[string]any{"code": 0, "msg": "", "data": r.countryPlaylistVO(strings.TrimPrefix(guid, CountryGUIDPrefix))})
	default:
		r.forward(w, req)
	}
}

// handlePlaylistDetailList 歌单内歌曲列表。
func (r *Relay) handlePlaylistDetailList(w http.ResponseWriter, req *http.Request) {
	q := req.URL.Query()
	guid := firstNonEmpty(q.Get("playlistGUID"), q.Get("playlistId"), q.Get("guid"))
	var stations []map[string]any
	switch {
	case guid == VirtualPlaylistGUID:
		stations = r.getRadioStations()
	case strings.HasPrefix(guid, TagGUIDPrefix):
		stations = r.getTagStations(strings.TrimPrefix(guid, TagGUIDPrefix))
	case strings.HasPrefix(guid, CountryGUIDPrefix):
		stations = r.getCountryStations(strings.TrimPrefix(guid, CountryGUIDPrefix))
	default:
		r.forward(w, req)
		return
	}
	for _, st := range stations {
		r.mu.Lock()
		r.stations[core.AsStr(st["stationuuid"])] = st
		r.mu.Unlock()
	}
	tracks := core.SearchToTracks(stations)
	total := len(tracks)
	page, size := pageSize(q, total)
	start := (page - 1) * size
	if start > len(tracks) {
		start = len(tracks)
	}
	end := start + size
	if end > len(tracks) {
		end = len(tracks)
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"code": 0, "msg": "",
		"data": map[string]any{
			"list": tracks[start:end], "total": total, "page": page, "pageSize": size,
		},
	})
}

func pageSize(q url.Values, total int) (page, size int) {
	page = 1
	if p := q.Get("page"); p != "" {
		if n, err := strconv.Atoi(p); err == nil && n >= 1 {
			page = n
		}
	}
	size = HotLimit
	if s := q.Get("size"); s != "" && s != "-1" && s != "0" {
		if n, err := strconv.Atoi(s); err == nil && n >= 1 {
			size = n
		}
	}
	return
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
