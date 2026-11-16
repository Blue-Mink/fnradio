package core

// 中国电台数据源：社区维护合集（czyt gist JSON + dazui 广播 m3u）。
// 所有台转成 radio-browser station 形态（stationuuid/name/url/url_resolved/codec/...），
// 前端播放/收藏/连通圆点/黑名单逻辑全部复用。拉取失败静默降级（无中国分组卡）。

import (
	"bufio"
	"encoding/json"
	"io"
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

// ---------- CNGroups 中国电台分组（有意义的顶层组） ----------

// CNGroupOrder 分组展示顺序；provinces 组在运行时按台数排序展开为逐省子组。
var CNGroupOrder = []string{"精选", "央广", "央视", "国广", "直辖市", "港澳台", "综合"}

// cnProvinceSet 直辖市与港澳台归组映射；其余省份名原样成组。
var cnSpecialGroups = map[string]string{
	"北京": "直辖市", "上海": "直辖市", "天津": "直辖市", "重庆": "直辖市",
	"香港": "港澳台", "澳门": "港澳台", "台湾": "港澳台",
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
	case strings.Contains(name, "香港") || strings.Contains(name, "台湾") ||
		strings.HasPrefix(name, "BCC") || strings.Contains(name, "ICRT") ||
		strings.Contains(name, "飛碟") || strings.Contains(name, "飞碟") ||
		strings.Contains(name, "KISS") || strings.Contains(name, "Hit Fm") || strings.Contains(name, "HitFM"):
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
	if n1+n2 == 0 {
		return // 双源全败：保留旧缓存不动
	}
	cnMu.Lock()
	cnCache = all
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
