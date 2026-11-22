package relay

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Blue-Mink/fnradio/internal/core"
)

const (
	stationsTTL  = 5 * time.Minute
	countriesTTL = 24 * time.Hour
	tagsTTL      = 24 * time.Hour
)

// getRadioStations 热门电台（5min 缓存 + 过滤死台）。
func (r *Relay) getRadioStations() []map[string]any {
	r.hotMu.Lock()
	defer r.hotMu.Unlock()
	now := time.Now()
	if len(r.hotList) > 0 && now.Sub(r.hotTS) < stationsTTL {
		return r.filterDead(r.hotList)
	}
	st := core.HotStations(HotLimit)
	if len(st) > 0 {
		r.hotList = st
		r.hotTS = now
		r.radioCount = len(st)
	}
	return r.filterDead(st)
}

// getCountries 国家列表（1 天 TTL）。
func (r *Relay) getCountries() []map[string]any {
	r.ctMu.Lock()
	defer r.ctMu.Unlock()
	now := time.Now()
	if len(r.countries) > 0 && now.Sub(r.countriesTS) < countriesTTL {
		return r.countries
	}
	all := core.ListCountries()
	if len(all) == 0 {
		return r.countries
	}
	// 台湾/香港/澳门不作为独立「国家」标签：从国家列表剔除，电台归入中国电台源对应分组。
	filt := all[:0]
	for _, c := range all {
		cc := strings.ToUpper(core.AsStr(c["iso_3166_1"]))
		if cc == "TW" || cc == "HK" || cc == "MO" {
			continue
		}
		filt = append(filt, c)
	}
	all = filt
	sort.SliceStable(all, func(i, j int) bool {
		return core.AsInt(all[i]["stationcount"]) > core.AsInt(all[j]["stationcount"])
	})
	top := all
	if len(top) > CountryTopN {
		top = all[:CountryTopN]
	}
	var pinned []map[string]any
	for _, c := range all {
		cc := strings.ToUpper(core.AsStr(c["iso_3166_1"]))
		if PinnedCountries[cc] && !inList(top, c) {
			pinned = append(pinned, c)
		}
	}
	r.countries = append(append([]map[string]any{}, top...), pinned...)
	sort.SliceStable(r.countries, func(i, j int) bool {
		ci := strings.ToUpper(core.AsStr(r.countries[i]["iso_3166_1"]))
		cj := strings.ToUpper(core.AsStr(r.countries[j]["iso_3166_1"]))
		pi, pj := 0, 0
		if ci == "CN" {
			pi = 1
		}
		if cj == "CN" {
			pj = 1
		}
		return pi > pj
	})
	r.countriesTS = now
	return r.countries
}

func inList(list []map[string]any, c map[string]any) bool {
	cc := core.AsStr(c["iso_3166_1"])
	for _, x := range list {
		if core.AsStr(x["iso_3166_1"]) == cc {
			return true
		}
	}
	return false
}

// getCountryStations 按国家码拉电台（5min 缓存）。
func (r *Relay) getCountryStations(cc string) []map[string]any {
	r.ctMu.Lock()
	defer r.ctMu.Unlock()
	now := time.Now()
	if cached, ok := r.ctStations[cc]; ok && now.Sub(r.ctStationsTS[cc]) < stationsTTL {
		return cached
	}
	st := core.CountryStations(cc, CountryLimit)
	if len(st) > 0 {
		r.ctStations[cc] = st
		r.ctStationsTS[cc] = now
	}
	return st
}

// codec 垃圾标签。
var codecTags = map[string]bool{
	"aac": true, "mp3": true, "flac": true, "ogg": true, "wma": true, "m4a": true,
	"hls": true, "m3u": true, "mpeg": true, "opus": true, "aac+": true, "aacplus": true,
	"streaming": true, "icecast": true, "shoutcast": true,
}

var tagBlacklist = map[string]bool{
	"24/7": true, "acir": true, "acir online": true, "acapulco": true, "adulta": true,
	"a cappella": true, "90s y más": true, "80s en español": true, "70 80 hits": true,
}

var decadeRE = regexp.MustCompile(`^(?:19|20)?(\d{2})0?(?:s|'s|er|ies)?$`)

func tagDecadeKey(name string) string {
	m := decadeRE.FindStringSubmatch(strings.TrimSpace(name))
	if m == nil {
		return ""
	}
	d, _ := strconv.Atoi(m[1])
	if d%10 == 0 {
		return strconv.Itoa(d) + "s"
	}
	return ""
}

func isJunkTag(name string) bool {
	n := strings.TrimSpace(name)
	ln := strings.ToLower(n)
	if codecTags[ln] || tagBlacklist[n] {
		return true
	}
	if strings.Contains(n, "@") || strings.Contains(n, "http") || strings.Contains(n, "://") {
		return true
	}
	if regexp.MustCompile(`\d+\.\d+\s*(fm|am|mhz|khz)`).MatchString(ln) {
		return true
	}
	if regexp.MustCompile(`^[\d\s.]+$`).MatchString(n) {
		return true
	}
	if len([]rune(n)) <= 2 {
		return true
	}
	return false
}

// getTags 过滤后的流派标签列表（1 天 TTL，剔除年代标签）。
func (r *Relay) getTags() []map[string]any {
	r.ctMu.Lock()
	defer r.ctMu.Unlock()
	now := time.Now()
	if len(r.tags) > 0 && now.Sub(r.tagsTS) < tagsTTL {
		return r.tags
	}
	all := core.ListTags()
	var picked []map[string]any
	if len(all) > 0 {
		sort.SliceStable(all, func(i, j int) bool {
			return core.AsInt(all[i]["stationcount"]) > core.AsInt(all[j]["stationcount"])
		})
		for _, t := range all {
			name := strings.TrimSpace(core.AsStr(t["name"]))
			cnt := core.AsInt(t["stationcount"])
			if name == "" || cnt < TagMinCount {
				continue
			}
			if isJunkTag(name) {
				continue
			}
			if tagDecadeKey(name) != "" {
				continue // 年代标签进「年龄」分组，不进流派
			}
			picked = append(picked, t)
			if len(picked) >= TagTopN {
				break
			}
		}
	}
	var pinned []map[string]any
	for _, pt := range PinnedTags {
		if hasTag(picked, pt.En) {
			continue
		}
		pinned = append(pinned, map[string]any{"name": pt.En, "stationcount": 0, "pinned": true})
	}
	if len(pinned) > 0 || len(picked) > 0 {
		r.tags = append(pinned, picked...)
		r.tagsTS = now
	}
	return r.tags
}

// getDecades 年代标签列表（1 天 TTL，按年代升序）。
func (r *Relay) getDecades() []map[string]any {
	r.ctMu.Lock()
	defer r.ctMu.Unlock()
	now := time.Now()
	if len(r.decades) > 0 && now.Sub(r.decadesTS) < tagsTTL {
		return r.decades
	}
	all := core.ListTags()
	byKey := map[string]int{}
	if len(all) > 0 {
		for _, t := range all {
			name := strings.TrimSpace(core.AsStr(t["name"]))
			if name == "" || isJunkTag(name) {
				continue
			}
			dk := tagDecadeKey(name)
			if dk == "" {
				continue
			}
			byKey[dk] += core.AsInt(t["stationcount"])
		}
	}
	keys := make([]string, 0, len(byKey))
	for k := range byKey {
		keys = append(keys, k)
	}
	sort.SliceStable(keys, func(i, j int) bool {
		return decadeSortKey(keys[i]) < decadeSortKey(keys[j])
	})
	out := make([]map[string]any, 0, len(keys))
	for _, k := range keys {
		out = append(out, map[string]any{"name": k, "stationcount": byKey[k], "pinned": true})
	}
	if len(out) > 0 {
		r.decades = out
		r.decadesTS = now
	}
	return r.decades
}

// decadeSortKey 年代排序键（0s/10s/20s 视为 2000 年代之后，30s~90s 视为 19xx）。
func decadeSortKey(decade string) int {
	d, err := strconv.Atoi(strings.TrimSuffix(strings.TrimSpace(decade), "s"))
	if err != nil {
		return 10000
	}
	if d <= 29 {
		return 2000 + d
	}
	return 1900 + d
}

func hasTag(list []map[string]any, name string) bool {
	for _, t := range list {
		if core.AsStr(t["name"]) == name {
			return true
		}
	}
	return false
}

// getTagStations 按标签拉电台（5min 缓存）。
func (r *Relay) getTagStations(tag string) []map[string]any {
	r.ctMu.Lock()
	defer r.ctMu.Unlock()
	now := time.Now()
	if cached, ok := r.tagStations[tag]; ok && now.Sub(r.tagStationsTS[tag]) < stationsTTL {
		return cached
	}
	st := core.TagStations(tag, TagLimit)
	if len(st) > 0 {
		r.tagStations[tag] = st
		r.tagStationsTS[tag] = now
	}
	return st
}

// getLanguages 语言列表（1 天 TTL，按台数降序）。
func (r *Relay) getLanguages() []map[string]any {
	r.ctMu.Lock()
	defer r.ctMu.Unlock()
	now := time.Now()
	if len(r.languages) > 0 && now.Sub(r.languagesTS) < tagsTTL {
		return r.languages
	}
	all := core.ListLanguages()
	var picked []map[string]any
	if len(all) > 0 {
		sort.SliceStable(all, func(i, j int) bool {
			return core.AsInt(all[i]["stationcount"]) > core.AsInt(all[j]["stationcount"])
		})
		for _, l := range all {
			name := strings.TrimSpace(core.AsStr(l["name"]))
			cnt := core.AsInt(l["stationcount"])
			if name == "" || cnt < LanguageMinCount {
				continue
			}
			picked = append(picked, l)
			if len(picked) >= LanguageTopN {
				break
			}
		}
	}
	if len(picked) > 0 {
		r.languages = picked
		r.languagesTS = now
	}
	return r.languages
}

// getLanguageStations 按语言拉电台（5min 缓存）。
func (r *Relay) getLanguageStations(lang string) []map[string]any {
	r.ctMu.Lock()
	defer r.ctMu.Unlock()
	now := time.Now()
	if cached, ok := r.langStations[lang]; ok && now.Sub(r.langStationsTS[lang]) < stationsTTL {
		return cached
	}
	st := core.LanguageStations(lang, LanguageLimit)
	if len(st) > 0 {
		r.langStations[lang] = st
		r.langStationsTS[lang] = now
	}
	return st
}

// filterDead 过滤已知连不上的电台（按 stream host 负缓存）。
func (r *Relay) filterDead(stations []map[string]any) []map[string]any {
	out := make([]map[string]any, 0, len(stations))
	for _, st := range stations {
		host := core.StreamHost(core.StationStreamURL(st))
		if host != "" && r.conn.isFail(host) {
			continue
		}
		out = append(out, st)
	}
	return out
}

// warm 后台预热（国家 + 标签 + 年代 + 语言 + 热门 + 流派计数 + 连通性预检）。
func (r *Relay) warm() {
	_ = r.getCountries()
	_ = r.getTags()
	_ = r.getDecades()
	_ = r.getLanguages()
	stations := r.getRadioStations()
	for _, pt := range PinnedTags {
		if st := r.getTagStations(pt.En); len(st) > 0 {
			r.ctMu.Lock()
			for _, t := range r.tags {
				if core.AsStr(t["name"]) == pt.En {
					t["stationcount"] = len(st)
				}
			}
			r.ctMu.Unlock()
		}
	}
	if len(stations) > 0 && r.ConnAuto() {
		r.conn.prewarm(stations)
	}
	r.writeStatus()
}
