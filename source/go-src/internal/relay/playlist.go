package relay

import (
	"encoding/json"
	"net/http"
	"net/url"
	"sort"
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

// tagGroups 把流派标签按音乐家族拆成多个平铺分组（不做二级页）。
// 键顺序即首页展示顺序；每张卡仍走原有 tag 查询，无新接口。
var tagGroups = []struct {
	Key   string
	Zh    string
	En    string
	Names []string
}{
	{"popular", "流行热播", "Popular & Hits", []string{
		"pop", "hits", "top 40", "dance", "pop rock", "pop music",
		"adult contemporary", "adult hits", "classic hits", "oldies",
		"variety", "entertainment", "disco", "chart", "top",
	}},
	{"styles", "风格", "Styles", []string{
		"rock", "classic rock", "alternative", "metal", "punk", "indie",
		"jazz", "classical", "opera", "blues", "folk", "country",
		"soul", "funk", "reggae", "latin", "salsa", "hip hop", "rap",
		"gospel", "christian", "religious", "world", "african music",
		"acoustic", "active rock", "adult album alternative",
	}},
	{"electronic", "电子舞曲", "Electronic", []string{
		"electronic", "edm", "house", "techno", "trance", "dubstep",
		"drum and bass", "electro", "synthpop", "ai music",
	}},
	{"talk", "资讯谈话", "News & Talk", []string{
		"news", "talk", "news talk", "sports", "public radio",
		"community radio", "local news", "information", "culture",
	}},
	{"moods", "场景氛围", "Moods & Scenes", []string{
		"ambient", "chillout", "lounge", "easy listening", "sleep",
		"study", "workout", "party", "driving", "coffee", "romantic",
	}},
}

// tagGroupZh / tagGroupEn 中文标签补全（不在 PinnedTags 白名单里的新标签）。
var tagGroupZh = map[string]string{
	"pop": "流行", "hits": "热播", "top 40": "电台榜", "dance": "舞曲",
	"pop rock": "流行摇滚", "pop music": "流行音乐",
	"adult contemporary": "成人当代", "adult hits": "成人热播",
	"classic hits": "经典金曲", "oldies": "怀旧",
	"variety": "综合", "entertainment": "娱乐", "disco": "迪斯科",
	"chart": "排行榜", "top": "榜单",
	"rock": "摇滚", "classic rock": "经典摇滚", "alternative": "另类",
	"metal": "金属", "punk": "朋克", "indie": "独立",
	"jazz": "爵士", "classical": "古典", "opera": "歌剧",
	"blues": "布鲁斯", "folk": "民谣", "country": "乡村",
	"soul": "灵魂", "funk": "放克", "reggae": "雷鬼",
	"latin": "拉丁", "salsa": "萨尔萨", "hip hop": "嘻哈",
	"rap": "说唱", "gospel": "福音", "christian": "基督教",
	"religious": "宗教", "world": "世界音乐", "african music": "非洲音乐",
	"acoustic": "原声", "active rock": "硬摇滚",
	"adult album alternative": "成人另类",
	"electronic":              "电子", "edm": "电子舞曲", "house": "浩室",
	"techno": "科技舞曲", "trance": "迷幻", "dubstep": "回响贝斯",
	"drum and bass": "鼓打贝斯", "electro": "电音",
	"synthpop": "合成器流行", "ai music": "AI 音乐",
	"news": "新闻", "talk": "谈话", "news talk": "新闻谈话",
	"sports": "体育", "public radio": "公共广播",
	"community radio": "社区广播", "local news": "本地新闻",
	"information": "资讯", "culture": "文化",
	"ambient": "氛围", "chillout": "弛放", "lounge": "沙发音乐",
	"easy listening": "轻音乐", "sleep": "睡眠", "study": "学习",
	"workout": "健身", "party": "派对", "driving": "驾车",
	"coffee": "咖啡", "romantic": "浪漫",
}

// groupLabel 优先用 PinnedTags 的中文，再补本表，最后回落原文。
func groupLabel(en string) string {
	if v := pinnedZh(en); v != en {
		return v
	}
	if v, ok := tagGroupZh[en]; ok {
		return v
	}
	return en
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

// HomeCategories 返回首页分组分类（多组平铺，不做二级页）。
// 原 37 张混在一起的「流派」按 tagGroups 拆成流行热播/风格/电子舞曲/资讯谈话/场景氛围；
// 年代/国家/语言仍各自一组。所有卡沿用原有 tag 查询，无新接口。
func (r *Relay) HomeCategories() map[string]any {
	// 先把 getTags() 建成 name -> VO，按组白名单取，缺失的组标签按 0 台补位。
	byName := map[string]map[string]any{}
	for _, t := range r.getTags() {
		name := strings.TrimSpace(core.AsStr(t["name"]))
		if name == "" {
			continue
		}
		byName[strings.ToLower(name)] = map[string]any{
			"name": name, "label": groupLabel(name),
			"count": core.AsInt(t["stationcount"]), "icon": cover.TagIcon(name),
		}
	}

	out := map[string]any{}
	for _, grp := range tagGroups {
		items := make([]map[string]any, 0, len(grp.Names))
		for _, n := range grp.Names {
			vo := byName[strings.ToLower(n)]
			if vo == nil {
				vo = map[string]any{
					"name": n, "label": groupLabel(n),
					"count": 0, "icon": cover.TagIcon(n),
				}
			}
			items = append(items, vo)
		}
		out[grp.Key] = items
	}
	out["_groups"] = func() []map[string]any {
		g := make([]map[string]any, 0, len(tagGroups))
		for _, x := range tagGroups {
			g = append(g, map[string]any{"key": x.Key, "zh": x.Zh, "en": x.En})
		}
		return g
	}()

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
			"icon":  cover.LanguageIcon(name),
		})
	}

	out["decades"] = decades
	out["countries"] = countries
	out["languages"] = languages
	return out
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
// decadePlaylistVO / languagePlaylistVO 年代、语言虚拟歌单卡片（飞牛音乐侧与世界之声首页一致）。
func decadePlaylistVO(name string, count int) map[string]any {
	return playlistVO(TagGUIDPrefix+name, VirtualPlaylistName+" · "+decadeZh(name), count, TagCoverID+"-"+name)
}
func languagePlaylistVO(name string, count int) map[string]any {
	return playlistVO(LanguageGUIDPrefix+name, VirtualPlaylistName+" · "+core.LanguageLabel(name), count, LanguageCoverID+"-"+name)
}

// cnGroupPlaylistVO 中国电台分组歌单（首页 /gr-cn 的央广/央视/各省等，与首页同源同图标）。
func cnGroupPlaylistVO(name string, count int) map[string]any {
	label := name
	if name == "精选" {
		label = "精选电台"
	}
	return playlistVO(CNGUIDPrefix+name, VirtualPlaylistName+" · 中国电台 · "+label, count, CNCoverID+"-"+name)
}

func (r *Relay) virtualPlaylistVOs() []map[string]any {
	vos := []map[string]any{r.virtualPlaylistVO()}
	// 与世界之声首页分组一致：用 tagGroups 全量标签建歌单，不再受 r.tags(TagTopN=24) 截断。
	seen := map[string]bool{}
	for _, grp := range tagGroups {
		for _, tag := range grp.Names {
			k := strings.ToLower(strings.TrimSpace(tag))
			if tag == "" || seen[k] {
				continue
			}
			seen[k] = true
			vos = append(vos, r.tagPlaylistVO(tag))
		}
	}
	// 补上 r.tags 里不在 tagGroups 白名单的标签（如年度新标签），避免遗漏
	for _, t := range r.tags {
		tag := strings.TrimSpace(core.AsStr(t["name"]))
		k := strings.ToLower(tag)
		if tag == "" || seen[k] {
			continue
		}
		seen[k] = true
		vos = append(vos, r.tagPlaylistVO(tag))
	}
	// 中国电台社区合集分组（/gr-cn）：位置与世界之声首页一致——流派之后、年代之前。
	cnCounts := core.CNGroupCounts()
	for _, g := range core.CNGroupOrder {
		if n := cnCounts[g]; n > 0 {
			vos = append(vos, cnGroupPlaylistVO(g, n))
		}
	}
	inOrder := map[string]bool{}
	for _, g := range core.CNGroupOrder {
		inOrder[g] = true
	}
	type cnKV struct {
		name string
		n    int
	}
	var rest []cnKV
	for g, n := range cnCounts {
		if n > 0 && !inOrder[g] {
			rest = append(rest, cnKV{g, n})
		}
	}
	sort.SliceStable(rest, func(i, j int) bool { return rest[i].n > rest[j].n })
	for _, kv := range rest {
		vos = append(vos, cnGroupPlaylistVO(kv.name, kv.n))
	}
	for _, d := range r.getDecades() {
		name := strings.TrimSpace(core.AsStr(d["name"]))
		if name == "" {
			continue
		}
		vos = append(vos, decadePlaylistVO(name, core.AsInt(d["stationcount"])))
	}
	for _, c := range r.countries {
		cc := strings.TrimSpace(core.AsStr(c["iso_3166_1"]))
		if cc == "" {
			continue
		}
		vos = append(vos, r.countryPlaylistVO(cc))
	}
	for _, l := range r.getLanguages() {
		name := strings.TrimSpace(core.AsStr(l["name"]))
		if name == "" {
			continue
		}
		vos = append(vos, languagePlaylistVO(name, core.AsInt(l["stationcount"])))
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
	case strings.HasPrefix(guid, LanguageGUIDPrefix):
		lang := strings.TrimPrefix(guid, LanguageGUIDPrefix)
		writeJSON(w, http.StatusOK, map[string]any{"code": 0, "msg": "", "data": languagePlaylistVO(lang, 0)})
	case strings.HasPrefix(guid, TagGUIDPrefix):
		writeJSON(w, http.StatusOK, map[string]any{"code": 0, "msg": "", "data": r.tagPlaylistVO(strings.TrimPrefix(guid, TagGUIDPrefix))})
	case strings.HasPrefix(guid, CNGUIDPrefix):
		group := strings.TrimPrefix(guid, CNGUIDPrefix)
		writeJSON(w, http.StatusOK, map[string]any{"code": 0, "msg": "", "data": cnGroupPlaylistVO(group, core.CNGroupCounts()[group])})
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
	case strings.HasPrefix(guid, LanguageGUIDPrefix):
		stations = r.getLanguageStations(strings.TrimPrefix(guid, LanguageGUIDPrefix))
	case strings.HasPrefix(guid, TagGUIDPrefix):
		stations = r.getTagStations(strings.TrimPrefix(guid, TagGUIDPrefix))
	case strings.HasPrefix(guid, CNGUIDPrefix):
		stations = core.CNStationsByGroup(strings.TrimPrefix(guid, CNGUIDPrefix), 300)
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
