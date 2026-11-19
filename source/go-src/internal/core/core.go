// Package core 实现 radio-browser 请求、guid 伪装、track VO 转换与连通性探测。
package core

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// radio-browser.info 镜像 host（多节点，任一可达即可）。
// 本机 IPv6 出站黑洞，故强制 IPv4 直连 + Host header（HTTP 80）。
var RadioHosts = []string{
	"de1.api.radio-browser.info",
	"all.api.radio-browser.info",
}

// RadioSources 电台数据源地址清单（radio-browser 社区镜像，供设置页展示）。
// 首项为服务端实际抓取使用的首选源，其余为前端直连回退 / 备用镜像。
var RadioSources = []string{
	"de1.api.radio-browser.info",
	"de2.api.radio-browser.info",
	"nl1.api.radio-browser.info",
	"at1.api.radio-browser.info",
	"us1.api.radio-browser.info",
	"fr1.api.radio-browser.info",
	"all.api.radio-browser.info",
}

// CNSourceList 中国电台社区合集接口清单（设置页只读展示；与 radio-browser 镜像不同，
// 这些是整包聚合接口，禁用会让「中国电台」分组整体消失，故不提供删除）。
// 每条按「接口名 — 干净端点」展示：都是返回电台数据的真实社区接口，
// 不暴露 github 仓库文件路径（那只是项目链接，不是接口）。
func CNSourceList() []string {
	return []string{
		"gist.githubusercontent.com/czyt/e1b1e45842ac69bda2c5ac8245c910b7/raw",
		"raw.githubusercontent.com/imDazui/Tvlist-awesome-m3u-m3u8/master/m3u/广播电台202506.m3u",
		"de1.api.radio-browser.info（radio-browser 中文台接口）",
		"iptv-org.github.io/iptv/languages/zho.m3u",
	}
}

var ipv4Cache sync.Map // host -> string

func ipv4(host string) string {
	if v, ok := ipv4Cache.Load(host); ok {
		return v.(string)
	}
	ip := ""
	addrs, err := net.DefaultResolver.LookupIPAddr(context.Background(), host)
	if err == nil {
		for _, a := range addrs {
			if v4 := a.IP.To4(); v4 != nil {
				ip = v4.String()
				break
			}
		}
	}
	ipv4Cache.Store(host, ip)
	return ip
}

// 节流：所有 radio-browser 请求共享最小间隔，避免预热/连点触发封 IP。
var (
	rateMu   sync.Mutex
	rateLast time.Time
)

const rateInterval = 400 * time.Millisecond

func throttle() {
	rateMu.Lock()
	defer rateMu.Unlock()
	if d := time.Since(rateLast); d < rateInterval {
		time.Sleep(rateInterval - d)
	}
	rateLast = time.Now()
}

// HTTP 客户端（IPv4 直连 + Host header，不走系统代理）。
var httpClient = &http.Client{
	Timeout: 12 * time.Second,
	Transport: &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			d := &net.Dialer{Timeout: 8 * time.Second}
			return d.DialContext(ctx, "tcp4", addr)
		},
	},
}

// radioGet 请求 radio-browser，返回原始 JSON list（失败返回 nil）。
func radioGet(path string, params url.Values) []map[string]any {
	for _, host := range RadioHosts {
		ip := ipv4(host)
		if ip == "" {
			continue
		}
		throttle()
		u := "http://" + ip + path
		if len(params) > 0 {
			u += "?" + params.Encode()
		}
		req, err := http.NewRequest("GET", u, nil)
		if err != nil {
			continue
		}
		req.Host = host
		req.Header.Set("User-Agent", "fnradio/1.0")
		resp, err := httpClient.Do(req)
		if err != nil {
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		if resp.StatusCode != 200 {
			continue
		}
		var data []map[string]any
		if json.Unmarshal(body, &data) == nil {
			return data
		}
	}
	return nil
}

// radioGetObj 拉取 JSON 对象型响应（如 /json/stats）。radioGet 只认数组。
func radioGetObj(path string) map[string]any {
	for _, host := range RadioHosts {
		ip := ipv4(host)
		if ip == "" {
			continue
		}
		throttle()
		req, err := http.NewRequest("GET", "http://"+ip+path, nil)
		if err != nil {
			continue
		}
		req.Host = host
		req.Header.Set("User-Agent", "fnradio/1.0")
		resp, err := httpClient.Do(req)
		if err != nil {
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		if resp.StatusCode != 200 {
			continue
		}
		var obj map[string]any
		if json.Unmarshal(body, &obj) == nil {
			return obj
		}
	}
	return nil
}

// LibraryStats 返回 radio-browser 库级统计（全库台数/标签数等）。
// 与本机缓存的抽样列表无关，用作「电台总数」的权威口径。
func LibraryStats() map[string]any {
	obj := radioGetObj("/json/stats")
	if obj == nil {
		return nil
	}
	out := map[string]any{}
	for _, k := range []string{"stations", "stations_broken", "tags", "languages", "countries"} {
		if v, ok := obj[k]; ok {
			out[k] = AsInt(v)
		}
	}
	return out
}

// fetchStations 拉取含 stationuuid 的电台列表。
func fetchStations(path string, params url.Values) []map[string]any {
	var out []map[string]any
	for _, s := range radioGet(path, params) {
		if s != nil && s["stationuuid"] != nil {
			out = append(out, s)
		}
	}
	return out
}

func asStr(v any) string { s, _ := v.(string); return s }

// AsStr 导出字符串取值。
func AsStr(v any) string { return asStr(v) }

func asInt(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case json.Number:
		i, _ := n.Int64()
		return int(i)
	}
	if s, ok := v.(string); ok {
		i, _ := strconv.Atoi(s)
		return i
	}
	return 0
}

// AsInt 导出整数取值。
func AsInt(v any) int { return asInt(v) }

// HotStations 热门电台。topvote/N 在 N>=500 时服务端要 8~12s 且常被超时截断，
// 导致热门池为空、首屏很慢。改为 search(order=votes) 并发分页，每页 200，
// 5 页并行拉取后按 votes 归并，既保住 1000 台又把耗时压到单页水平(~3s)。
func HotStations(limit int) []map[string]any {
	if limit <= 0 {
		return nil
	}
	const page = 200
	if limit <= page {
		return fetchStations("/json/stations/topvote/"+strconv.Itoa(limit), nil)
	}
	pages := (limit + page - 1) / page
	results := make([][]map[string]any, pages)
	var wg sync.WaitGroup
	for i := 0; i < pages; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			off := idx * page
			n := page
			if remain := limit - off; remain < n {
				n = remain
			}
			v := url.Values{
				"order":      {"votes"},
				"reverse":    {"true"},
				"hidebroken": {"true"},
				"limit":      {strconv.Itoa(n)},
				"offset":     {strconv.Itoa(off)},
			}
			results[idx] = fetchStations("/json/stations/search", v)
		}(i)
	}
	wg.Wait()
	var out []map[string]any
	seen := map[string]bool{}
	for _, part := range results {
		for _, st := range part {
			uuid := asStr(st["stationuuid"])
			if uuid == "" || seen[uuid] {
				continue
			}
			seen[uuid] = true
			out = append(out, st)
			if len(out) >= limit {
				break
			}
		}
		if len(out) >= limit {
			break
		}
	}
	return out
}

// CountryStations 按国家码拉电台。
func CountryStations(countrycode string, limit int) []map[string]any {
	if countrycode == "" {
		return nil
	}
	return fetchStations("/json/stations/bycountrycodeexact/"+countrycode, url.Values{
		"limit": {strconv.Itoa(limit)}, "hidebroken": {"true"}, "order": {"votes"}, "reverse": {"true"},
	})
}

// ListCountries 国家列表。
func ListCountries() []map[string]any {
	var out []map[string]any
	for _, c := range radioGet("/json/countries", nil) {
		if c != nil && c["iso_3166_1"] != nil {
			out = append(out, c)
		}
	}
	return out
}

// ListLanguages 语言列表。
func ListLanguages() []map[string]any {
	var out []map[string]any
	for _, l := range radioGet("/json/languages", nil) {
		if l != nil && l["name"] != nil {
			out = append(out, l)
		}
	}
	return out
}

// LanguageStations 按语言拉电台。
func LanguageStations(language string, limit int) []map[string]any {
	if language == "" {
		return nil
	}
	return fetchStations("/json/stations/search", url.Values{
		"language": {language}, "limit": {strconv.Itoa(limit)}, "hidebroken": {"true"}, "order": {"votes"}, "reverse": {"true"},
	})
}

// ListTags 标签列表。
func ListTags() []map[string]any {
	var out []map[string]any
	for _, t := range radioGet("/json/tags", nil) {
		if t != nil && t["name"] != nil {
			out = append(out, t)
		}
	}
	return out
}

// TagStations 按标签拉电台。
func TagStations(tag string, limit int) []map[string]any {
	if tag == "" {
		return nil
	}
	return fetchStations("/json/stations/search", url.Values{
		"tag": {tag}, "limit": {strconv.Itoa(limit)}, "hidebroken": {"true"}, "order": {"votes"}, "reverse": {"true"},
	})
}

// SearchStations 搜电台。
func SearchStations(keyword string, limit int) []map[string]any {
	if keyword == "" {
		return nil
	}
	return fetchStations("/json/stations/search", url.Values{
		"name": {keyword}, "limit": {strconv.Itoa(limit)}, "hidebroken": {"true"}, "order": {"votes"}, "reverse": {"true"},
	})
}

// StationByUUID 按 stationuuid 查单条。
func StationByUUID(sid string) map[string]any {
	data := radioGet("/json/stations/byuuid/"+sid, nil)
	if len(data) > 0 {
		return data[0]
	}
	return nil
}

// guid 伪装
const (
	guidPrefix = "online:radio:"
	radioTag   = "[电台] "
)

func md5Hex(s string) string {
	h := md5.Sum([]byte(s))
	return hex.EncodeToString(h[:])
}

// FakeGUID real guid -> 官方 32-hex 形态（确定性）。
func FakeGUID(realGUID string) string { return md5Hex("fnradio::" + realGUID) }

// RadioGUID stationuuid -> real guid。
func RadioGUID(stationuuid string) string { return guidPrefix + stationuuid }

// ResolveGUID 32-hex -> real guid；非映射值原样返回。
func ResolveGUID(candidate string, knownSids []string) string {
	if strings.HasPrefix(candidate, guidPrefix) {
		return candidate
	}
	for _, sid := range knownSids {
		if FakeGUID(RadioGUID(sid)) == candidate {
			return RadioGUID(sid)
		}
	}
	return candidate
}

var codecRE = regexp.MustCompile(`\s*[|/]\s*(MP3|AAC\+?|AAC|FLAC|OGG|OPUS|HLS|HTTP|HE-AAC|M3U8?)\s*$`)

func cleanStationName(name string) string {
	c := codecRE.ReplaceAllString(name, "")
	c = strings.TrimSpace(c)
	if c == "" {
		return strings.TrimSpace(name)
	}
	return c
}

func extFor(codec string) string {
	c := strings.ToUpper(codec)
	if strings.Contains(c, "AAC") || strings.Contains(c, "HE-AAC") {
		return "aac"
	}
	if strings.Contains(c, "OGG") {
		return "ogg"
	}
	if strings.Contains(c, "FLAC") {
		return "flac"
	}
	return "mp3"
}

func stationStreamURL(st map[string]any) string {
	if u := asStr(st["url_resolved"]); u != "" {
		return u
	}
	return asStr(st["url"])
}

// StationStreamURL 导出流 URL 取值。
func StationStreamURL(st map[string]any) string { return stationStreamURL(st) }

// StreamHost 提取流 URL 的 host（仅主机名小写，无端口）。
func StreamHost(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

// ProxyGet 反代任意 radio-browser 路径，返回原始响应字节与状态码（供 /rb 中转）。
func ProxyGet(path string, params url.Values) (body []byte, status int, ok bool) {
	for _, host := range RadioHosts {
		ip := ipv4(host)
		if ip == "" {
			continue
		}
		throttle()
		u := "http://" + ip + path
		if len(params) > 0 {
			u += "?" + params.Encode()
		}
		req, err := http.NewRequest("GET", u, nil)
		if err != nil {
			continue
		}
		req.Host = host
		req.Header.Set("User-Agent", "fnradio-fpk/1.2")
		resp, err := httpClient.Do(req)
		if err != nil {
			continue
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		return b, resp.StatusCode, resp.StatusCode == http.StatusOK
	}
	return nil, 0, false
}
