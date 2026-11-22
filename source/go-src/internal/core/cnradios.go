package core

// 中国电台数据源：社区维护合集（czyt gist JSON + dazui 广播 m3u）。
// 所有台转成 radio-browser station 形态（stationuuid/name/url/url_resolved/codec/...），
// 前端播放/收藏/连通圆点/黑名单逻辑全部复用。拉取失败静默降级（无中国分组卡）。

import (
	"bufio"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

// cnFetchPrefixes 拉取镜像前缀（raw.githubusercontent 直连常被墙，优先走 gh 前缀代理）。
var cnFetchPrefixes = []string{
	"https://gh-proxy.com/",
	"https://ghfast.top/",
	"",
}

const (
	cnSourceGist = "gist.githubusercontent.com/czyt/e1b1e45842ac69bda2c5ac8245c910b7/raw"
	cnSourceM3U  = "raw.githubusercontent.com/imDazui/Tvlist-awesome-m3u-m3u8/master/m3u/%E5%B9%BF%E6%92%AD%E7%94%B5%E5%8F%B0202506.m3u"
	// radio-browser 中国台接口：hidebroken，带可播直链 + 台标。补齐 czyt/dazui 的失效 CDN 死链。
	cnSourceRB = "de1.api.radio-browser.info/json/stations/search?countrycode=CN&hidebroken=true&limit=200&order=clickcount&reverse=true"
	// 台湾电台源：radio-browser TW（hidebroken、可播直链），归入中国电台源「台湾」分组。
	cnSourceRBTw = "de1.api.radio-browser.info/json/stations/search?countrycode=TW&hidebroken=true&limit=200&order=clickcount&reverse=true"
	// 香港/澳门电台源：radio-browser HK/MO，归入中国电台源「港澳台」分组。
	cnSourceRBHK = "de1.api.radio-browser.info/json/stations/search?countrycode=HK&hidebroken=true&limit=200&order=clickcount&reverse=true"
	cnSourceRBMO = "de1.api.radio-browser.info/json/stations/search?countrycode=MO&hidebroken=true&limit=200&order=clickcount&reverse=true"
)

var cnClient = &http.Client{Timeout: 20 * time.Second}

// cnFetch 依次尝试镜像前缀拉取。
func cnFetch(rawURL string) []byte {
	full := rawURL
	if !strings.HasPrefix(full, "http") {
		full = "https://" + rawURL
	}
	for _, p := range cnFetchPrefixes {
		u := p + full
		req, err := http.NewRequest("GET", u, nil)
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", "fnradio/1.0")
		resp, err := cnClient.Do(req)
		if err != nil {
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 12<<20))
		resp.Body.Close()
		if resp.StatusCode == 200 && len(body) > 100 {
			return body
		}
	}
	return nil
}

// 可播判定（浏览器 Audio / hls.js 能吃的协议）。
var cnPlayableRE = regexp.MustCompile(`(?i)\.(m3u8|mp3|aac|flac|ogg|opus)(\?|$)`)

// cnPickURL 从 urls 列表挑最佳可播地址（m3u8 > mp3 > aac > 其它 http 可播）。
func cnPickURL(urls []any) string {
	var fallback string
	for _, ext := range []string{".m3u8", ".mp3", ".aac"} {
		for _, u := range urls {
			s, _ := u.(string)
			if s == "" || !strings.HasPrefix(s, "http") {
				continue
			}
			l := strings.ToLower(s)
			if strings.Contains(l, ext) && (ext != ".mp3" || strings.HasSuffix(l, ext) || strings.Contains(l, ext+"?")) {
				return s
			}
			if fallback == "" && cnPlayableRE.MatchString(l) {
				fallback = s
			}
		}
		if fallback != "" && ext != ".m3u8" {
			break
		}
	}
	return fallback
}

func codecForCN(u string) string {
	l := strings.ToLower(u)
	switch {
	case strings.Contains(l, ".m3u8"):
		return "HLS"
	case strings.Contains(l, ".aac"):
		return "AAC"
	case strings.Contains(l, ".flac"), strings.Contains(l, ".ogg"), strings.Contains(l, ".opus"):
		return "OGG"
	default:
		return "MP3"
	}
}

// cnStationFrom 合成 radio-browser station 形态。
func cnStationFrom(name, url, group, src string) map[string]any {
	if name == "" || url == "" {
		return nil
	}
	id := "cn-" + md5Hex(name + "|" + url)[:12]
	return map[string]any{
		"stationuuid":  id,
		"name":         name,
		"url":          url,
		"url_resolved": url,
		"codec":        codecForCN(url),
		"country":      "中国",
		"countrycode":  "CN",
		"language":     "chinese",
		"tags":         group,
		"votes":        0,
		"clickcount":   0,
		"favicon":      "",
		"source":       src,
	}
}

// ---------- czyt gist JSON 解析 ----------

func parseCzytJSON(body []byte, out map[string]map[string]any) int {
	var arr []map[string]any
	if json.Unmarshal(body, &arr) != nil {
		return 0
	}
	n := 0
	for _, it := range arr {
		name := strings.TrimSpace(asStr(it["name"]))
		url := cnPickURL(toAnySlice(it["urls"]))
		if name == "" || url == "" {
			continue
		}
		// 子分组：取「国内电台」下的第二层（省份/央广/央视/国广/网络），推荐/精选标「精选」
		group := ""
		if cats, ok := it["categories"].([]any); ok {
			for _, g := range cats {
				gl, ok2 := g.([]any)
				if !ok2 || len(gl) == 0 {
					continue
				}
				lv1, _ := gl[0].(string)
				if lv1 == "国内电台" && len(gl) > 1 {
					group = asStr(gl[1])
				} else if lv1 == "推荐电台" || lv1 == "精选综合" {
					if group == "" {
						group = "精选"
					}
				}
			}
		}
		if group == "" {
			group = "综合"
		}
		id := "cn-" + md5Hex(name + "|" + url)[:12]
		if _, dup := out[id]; dup {
			continue
		}
		if st := cnStationFrom(name, url, group, "czyt"); st != nil {
			out[id] = st
			n++
		}
	}
	return n
}

// ---------- dazui 广播 m3u 解析 ----------

var cnM3UHeader = regexp.MustCompile(`(?i)^#EXTINF:\s*-?\d*\s*,\s*(.*)$`)

func parseCNM3U(body []byte, out map[string]map[string]any) int {
	sc := bufio.NewScanner(strings.NewReader(string(body)))
	sc.Buffer(make([]byte, 1024*1024), 1024*1024)
	n := 0
	name := ""
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "#EXTINF") {
			if m := cnM3UHeader.FindStringSubmatch(line); m != nil {
				name = strings.TrimSpace(m[1])
			}
			continue
		}
		if strings.HasPrefix(line, "#") {
			continue
		}
		if name == "" || !strings.HasPrefix(line, "http") {
			name = ""
			continue
		}
		l := strings.ToLower(line)
		// 有明确可播后缀直接收；无后缀的也收（台湾 revma 等经 302 后是 AAC/MP3 裸流，
		// 浏览器能 sniff；坏链由连通圆点如实标灰/黄）
		if !cnPlayableRE.MatchString(l) && !strings.HasPrefix(l, "http") {
			name = ""
			continue
		}
		id := "cn-" + md5Hex(name + "|" + line)[:12]
		grp := cnM3UGroup(name, line)
		if _, dup := out[id]; !dup && !cnHasNameGroup(out, name, grp) {
			if st := cnStationFrom(name, line, grp, "m3u"); st != nil {
				out[id] = st
				n++
			}
		}
		name = ""
	}
	return n
}

// ---------- radio-browser 中文台（可播直链 + 台标） ----------

// cnFetchDirect 直连拉取（不走 gh 镜像前缀；radio-browser API 是原生 JSON 接口）。
func cnFetchDirect(rawURL string) []byte {
	full := rawURL
	if !strings.HasPrefix(full, "http") {
		full = "https://" + full
	}
	req, err := http.NewRequest("GET", full, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("User-Agent", "fnradio/1.0")
	resp, err := cnClient.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode == 200 && len(body) > 100 {
		return body
	}
	return nil
}

// parseRBCN 解析 radio-browser 中文台，映射成统一 station（保留 favicon 台标）。
func parseRBCN(body []byte, out map[string]map[string]any) int {
	var arr []map[string]any
	if json.Unmarshal(body, &arr) != nil {
		return 0
	}
	n := 0
	for _, it := range arr {
		name := strings.TrimSpace(asStr(it["name"]))
		url := strings.TrimSpace(asStr(it["url_resolved"]))
		if url == "" {
			url = strings.TrimSpace(asStr(it["url"]))
		}
		if name == "" || !strings.HasPrefix(url, "http") {
			continue
		}
		id := "cn-" + md5Hex(name + "|" + url)[:12]
		if _, dup := out[id]; dup {
			continue
		}
		st := cnStationFrom(name, url, cnRBGroup(name, asStr(it["tags"])), "rb")
		if st == nil {
			continue
		}
		st["favicon"] = asStr(it["favicon"])
		st["votes"] = asInt(it["votes"])
		st["clickcount"] = asInt(it["clickcount"])
		out[id] = st
		n++
	}
	return n
}

// parseRBGroup 解析 radio-browser 某地区台列表，统一归入指定组（group）并标注来源（source）。
func parseRBGroup(body []byte, out map[string]map[string]any, group, source string) int {
	var arr []map[string]any
	if json.Unmarshal(body, &arr) != nil {
		return 0
	}
	n := 0
	for _, it := range arr {
		name := strings.TrimSpace(asStr(it["name"]))
		url := strings.TrimSpace(asStr(it["url_resolved"]))
		if url == "" {
			url = strings.TrimSpace(asStr(it["url"]))
		}
		if name == "" || !strings.HasPrefix(url, "http") {
			continue
		}
		id := "cn-" + md5Hex(name + "|" + url)[:12]
		if _, dup := out[id]; dup {
			continue
		}
		st := cnStationFrom(name, url, group, source)
		if st == nil {
			continue
		}
		st["favicon"] = asStr(it["favicon"])
		st["votes"] = asInt(it["votes"])
		st["clickcount"] = asInt(it["clickcount"])
		out[id] = st
		n++
	}
	return n
}

// parseRBTw 解析 radio-browser 台湾台列表，统一归入「台湾」组（与 cnSourceRBTw 配套）。
func parseRBTw(body []byte, out map[string]map[string]any) int {
	return parseRBGroup(body, out, "台湾", "rb-tw")
}

// parseRBHK / parseRBMO 香港/澳门台归入「港澳台」组。
func parseRBHK(body []byte, out map[string]map[string]any) int {
	return parseRBGroup(body, out, "港澳台", "rb-hk")
}
func parseRBMO(body []byte, out map[string]map[string]any) int {
	return parseRBGroup(body, out, "港澳台", "rb-mo")
}

// cnRBGroup radio-browser 中文台按名称/标签归组。
func cnRBGroup(name, tags string) string {
	l := strings.ToLower(name + " " + tags)
	switch {
	case strings.Contains(name, "台湾") || strings.Contains(l, "taiwan"):
		return "台湾"
	case strings.Contains(name, "香港") || strings.Contains(name, "澳门") || strings.Contains(l, "hong kong"):
		return "港澳台"
	case strings.Contains(l, "cctv") || strings.Contains(name, "央视"):
		return "央视"
	case strings.Contains(l, "cnr") || strings.Contains(name, "央广") || strings.Contains(name, "中国之声"):
		return "央广"
	case strings.Contains(l, "cri") || strings.Contains(name, "国际广播") || strings.Contains(name, "环球资讯"):
		return "国广"
	default:
		return "网络"
	}
}

// ---------- 可达性探测：剔除死链（403 防盗链 / 超时 / 404） ----------

var cnProbeClient = &http.Client{
	Timeout: 5 * time.Second,
	Transport: &http.Transport{
		Proxy:                 nil,
		DialContext:           (&net.Dialer{Timeout: 3 * time.Second}).DialContext,
		ResponseHeaderTimeout: 4 * time.Second,
	},
}

// cnStreamAlive 探测单个流地址：403/404/5xx/超时/HTML 错误页视为死链；
// 200/206 且返回 manifest(#EXTM3U) 或裸音频字节视为可达。
func cnStreamAlive(raw string) bool {
	if raw == "" || !strings.HasPrefix(raw, "http") {
		return false
	}
	req, err := http.NewRequest("GET", raw, nil)
	if err != nil {
		return false
	}
	req.Header.Set("Range", "bytes=0-2047")
	req.Header.Set("User-Agent", "Mozilla/5.0")
	resp, err := cnProbeClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode == 403 || resp.StatusCode == 404 || resp.StatusCode >= 500 {
		return false
	}
	if resp.StatusCode != 200 && resp.StatusCode != 206 && resp.StatusCode != 301 && resp.StatusCode != 302 {
		return false
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	low := strings.ToLower(string(b))
	if strings.Contains(low, "<!doctype") || strings.Contains(low, "<html") || strings.Contains(low, "403 forbidden") {
		return false
	}
	if strings.Contains(string(b), "#EXTM3U") || len(b) >= 256 {
		return true
	}
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.Contains(ct, "audio") || strings.Contains(ct, "mpegurl") || strings.Contains(ct, "octet-stream") {
		return true
	}
	return len(b) > 0
}

// cnProbeAlive 并发探测所有台，返回只含可达台的新 map（不改传入 map，避免与读者竞态）
func cnProbeAlive(all map[string]map[string]any) map[string]map[string]any {
	type probeJob struct {
		id  string
		url string
	}
	jobs := make([]probeJob, 0, len(all))
	for id, st := range all {
		jobs = append(jobs, probeJob{id, asStr(st["url"])})
	}
	if len(jobs) == 0 {
		return all
	}
	type probeRes struct {
		id string
		ok bool
	}
	ch := make(chan probeJob, len(jobs))
	results := make(chan probeRes, len(jobs))
	workers := 32
	if len(jobs) < workers {
		workers = len(jobs)
	}
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range ch {
				results <- probeRes{j.id, cnStreamAlive(j.url)}
			}
		}()
	}
	for _, j := range jobs {
		ch <- j
	}
	close(ch)
	go func() { wg.Wait(); close(results) }()
	// 全探测完统一返回可达台的新 map（不原地改 all：all 已发布给读者，避免读写竞态）
	dead := make(map[string]bool)
	for r := range results {
		if !r.ok {
			dead[r.id] = true
		}
	}
	out := make(map[string]map[string]any, len(all))
	for id, st := range all {
		if !dead[id] {
			out[id] = st
		}
	}
	return out
}

// ---------- CNGroups 中国电台分组（有意义的顶层组） ----------

// CNGroupOrder 分组展示顺序；provinces 组在运行时按台数排序展开为逐省子组。
var CNGroupOrder = []string{"精选", "央广", "央视", "国广", "直辖市", "港澳台", "台湾", "综合"}

// cnProvinceSet 直辖市与港澳台归组映射；其余省份名原样成组。
var cnSpecialGroups = map[string]string{
	"北京": "直辖市", "上海": "直辖市", "天津": "直辖市", "重庆": "直辖市",
	"香港": "港澳台", "澳门": "港澳台", "台湾": "台湾",
}

func cnGroupOf(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "综合"
	}
	if g, ok := cnSpecialGroups[raw]; ok {
		return g
	}
	return raw
}

// cnM3UGroup m3u 台按名称/URL 归组（CNR→央广、CCTV→央视、CRI→国广、港台→港澳台、其余→综合）。
func cnM3UGroup(name, url string) string {
	l := strings.ToLower(url)
	switch {
	case strings.HasPrefix(name, "CNR") || strings.Contains(name, "央广"):
		return "央广"
	case strings.HasPrefix(name, "CCTV") || strings.Contains(name, "央视"):
		return "央视"
	case strings.HasPrefix(name, "CRI") || strings.Contains(name, "国广") || strings.Contains(l, "cri.cn"):
		return "国广"
	case strings.Contains(name, "台湾") || strings.Contains(name, "ICRT") ||
		strings.Contains(name, "飛碟") || strings.Contains(name, "飞碟") ||
		strings.Contains(name, "KISS") || strings.Contains(name, "Hit Fm") || strings.Contains(name, "HitFM"):
		return "台湾"
	case strings.Contains(name, "香港") || strings.HasPrefix(name, "BCC"):
		return "港澳台"
	default:
		return "综合"
	}
}

// cnHasNameGroup out 里是否已有同名同组台（m3u 与 czyt 去重，m3u 为补充源）。
func cnHasNameGroup(out map[string]map[string]any, name, group string) bool {
	for _, st := range out {
		if asStr(st["name"]) == name && asStr(st["tags"]) == group {
			return true
		}
	}
	return false
}

// ---------- 缓存与拉取 ----------

var (
	cnMu       sync.Mutex
	cnCache    map[string]map[string]any // id -> station
	cnCacheTS  time.Time
	cnFetching bool
)

const cnTTL = 6 * time.Hour

// CNStations 全量中国电台（双源聚合，6h 缓存；未拉到返回 nil）。
func CNStations() []map[string]any {
	cnMu.Lock()
	defer cnMu.Unlock()
	now := time.Now()
	if cnCache != nil && now.Sub(cnCacheTS) < cnTTL {
		return cnToList(cnCache)
	}
	if cnFetching {
		return cnToList(cnCache) // 正在拉取：返回旧缓存（可能 nil）
	}
	cnFetching = true
	go cnFetchAll()
	return cnToList(cnCache)
}

func cnToList(m map[string]map[string]any) []map[string]any {
	out := make([]map[string]any, 0, len(m))
	for _, v := range m {
		out = append(out, v)
	}
	return out
}

func cnFetchAll() {
	defer func() {
		cnMu.Lock()
		cnFetching = false
		cnMu.Unlock()
	}()
	all := map[string]map[string]any{}
	n1 := 0
	if b := cnFetch(cnSourceGist); b != nil {
		n1 = parseCzytJSON(b, all)
	}
	n2 := 0
	if b := cnFetch(cnSourceM3U); b != nil {
		n2 = parseCNM3U(b, all)
	}
	// 第三源：radio-browser 中文台（可播直链 + 台标），补齐 czyt/dazui 的失效 CDN
	n3 := 0
	if b := cnFetchDirect(cnSourceRB); b != nil {
		n3 = parseRBCN(b, all)
	}
	// 第四源：radio-browser 台湾台（可播直链），归入中国电台源「台湾」分组。
	n4 := 0
	if b := cnFetchDirect(cnSourceRBTw); b != nil {
		n4 = parseRBTw(b, all)
	}
	// 第五/六源：radio-browser 香港/澳门台，归入中国电台源「港澳台」分组。
	n5 := 0
	if b := cnFetchDirect(cnSourceRBHK); b != nil {
		n5 = parseRBHK(b, all)
	}
	n6 := 0
	if b := cnFetchDirect(cnSourceRBMO); b != nil {
		n6 = parseRBMO(b, all)
	}
	if n1+n2+n3+n4+n5+n6 == 0 {
		return // 全源失败：保留旧缓存不动
	}
	// 可达性探测：剔除 403 防盗链 / 失效 CDN / 超时的死链（并发，探测期间 all 仍是私有 map）。
	alive := cnProbeAlive(all)
	if len(alive) == 0 {
		return // 全被判死链：保留旧缓存
	}
	// 探测完成后一次性发布（无读写竞态）。
	cnMu.Lock()
	cnCache = alive
	cnCacheTS = time.Now()
	cnMu.Unlock()
}

// CNStationsByGroup 按分组返回（group 为空=精选组）。provinces 在前端展开。
func CNStationsByGroup(group string, limit int) []map[string]any {
	all := CNStations()
	if len(all) == 0 {
		return nil
	}
	var out []map[string]any
	for _, st := range all {
		g := cnGroupOf(asStr(st["tags"]))
		if group == "" {
			// 精选组 = 推荐/精选/央广/央视/国广
			raw := asStr(st["tags"])
			if raw == "精选" || raw == "央广" || raw == "央视" || raw == "国广" {
				out = append(out, st)
			}
		} else if g == group {
			out = append(out, st)
		}
	}
	// 按名字稳定排序（保证分页一致）
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && asStr(out[j]["name"]) < asStr(out[j-1]["name"]); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

// CNGroupCounts 各分组台数（供首页卡片数字）。
func CNGroupCounts() map[string]int {
	all := CNStations()
	counts := map[string]int{}
	for _, st := range all {
		g := cnGroupOf(asStr(st["tags"]))
		counts[g]++
	}
	return counts
}

// toAnySlice any -> []any（nil 安全）。
func toAnySlice(v any) []any {
	if s, ok := v.([]any); ok {
		return s
	}
	return nil
}
