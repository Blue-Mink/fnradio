package core

import (
	"crypto/tls"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

func tlsClient(conn net.Conn, serverName string) net.Conn {
	cfg := &tls.Config{ServerName: serverName, InsecureSkipVerify: true}
	return tls.Client(conn, cfg)
}

// 常见国家英文名 -> 中文标签。
var countryZH = map[string]string{
	"Germany": "德国", "United States": "美国", "United Kingdom": "英国",
	"France": "法国", "Italy": "意大利", "Spain": "西班牙", "Portugal": "葡萄牙",
	"Netherlands": "荷兰", "Belgium": "比利时", "Switzerland": "瑞士",
	"Austria": "奥地利", "Poland": "波兰", "Czech Republic": "捷克",
	"Russia": "俄罗斯", "Ukraine": "乌克兰", "Sweden": "瑞典", "Norway": "挪威",
	"Finland": "芬兰", "Denmark": "丹麦", "Ireland": "爱尔兰", "Greece": "希腊",
	"Turkey": "土耳其", "Japan": "日本", "South Korea": "韩国", "China": "中国",
	"India": "印度", "Australia": "澳大利亚", "Canada": "加拿大", "Brazil": "巴西",
	"Mexico": "墨西哥", "Argentina": "阿根廷", "Chile": "智利",
	"Taiwan": "台湾", "Hong Kong": "香港", "Macau": "澳门", "Macao": "澳门",
	"Singapore": "新加坡", "Malaysia": "马来西亚", "Thailand": "泰国",
	"Indonesia": "印度尼西亚", "Vietnam": "越南", "Philippines": "菲律宾",
	"South Africa": "南非", "Egypt": "埃及", "Israel": "以色列",
	"Saudi Arabia": "沙特阿拉伯", "New Zealand": "新西兰",
	"Pakistan": "巴基斯坦", "Bangladesh": "孟加拉国",
}

// CountryLabel 国家英文名转中文标签，无匹配原样返回。
func CountryLabel(country string) string {
	if v, ok := countryZH[country]; ok {
		return v
	}
	c := strings.ToLower(country)
	switch {
	case strings.Contains(c, "united states") || c == "usa" || c == "us":
		return "美国"
	case strings.Contains(c, "united kingdom") || c == "uk":
		return "英国"
	case strings.Contains(c, "korea") && !strings.Contains(c, "north") && !strings.Contains(c, "democratic"):
		return "韩国"
	case strings.Contains(c, "north korea") || (strings.Contains(c, "korea") && strings.Contains(c, "democratic")):
		return "朝鲜"
	case strings.Contains(c, "russia"):
		return "俄罗斯"
	case strings.Contains(c, "czech"):
		return "捷克"
	case strings.Contains(c, "taiwan"):
		return "台湾"
	case strings.Contains(c, "hong kong") || c == "hk":
		return "香港"
	case strings.Contains(c, "macau") || strings.Contains(c, "macao") || c == "mo":
		return "澳门"
	case strings.Contains(c, "singapore"):
		return "新加坡"
	case strings.Contains(c, "malaysia"):
		return "马来西亚"
	case strings.Contains(c, "thailand"):
		return "泰国"
	case strings.Contains(c, "indonesia"):
		return "印度尼西亚"
	case strings.Contains(c, "viet nam") || strings.Contains(c, "vietnam"):
		return "越南"
	case strings.Contains(c, "philippines"):
		return "菲律宾"
	}
	return country
}

// 常见语言英文名 -> 中文标签。
var languageZH = map[string]string{
	"English": "英语", "Chinese": "中文", "Mandarin": "普通话", "Cantonese": "粤语",
	"Japanese": "日语", "Korean": "韩语", "French": "法语", "German": "德语",
	"Spanish": "西班牙语", "Italian": "意大利语", "Portuguese": "葡萄牙语",
	"Russian": "俄语", "Arabic": "阿拉伯语", "Hindi": "印地语",
	"Dutch": "荷兰语", "Polish": "波兰语", "Turkish": "土耳其语",
	"Swedish": "瑞典语", "Danish": "丹麦语", "Norwegian": "挪威语",
	"Finnish": "芬兰语", "Greek": "希腊语", "Czech": "捷克语",
	"Thai": "泰语", "Vietnamese": "越南语", "Indonesian": "印尼语",
	"Malay": "马来语", "Tagalog": "他加禄语", "Hebrew": "希伯来语",
	"Ukrainian": "乌克兰语", "Romanian": "罗马尼亚语", "Hungarian": "匈牙利语",
}

// LanguageLabel 语言英文名转中文标签，无匹配原样返回。
// 精确匹配（忽略大小写）优先；复合名（含空格，如 american english）保持原名，
// 避免与主语言标签重复；单词名再做包含匹配。
func LanguageLabel(language string) string {
	if v, ok := languageZH[language]; ok {
		return v
	}
	c := strings.ToLower(language)
	if v, ok := languageZHLower[c]; ok {
		return v
	}
	if strings.Contains(c, " ") {
		return language
	}
	switch {
	case strings.Contains(c, "english"):
		return "英语"
	case strings.Contains(c, "chinese") || strings.Contains(c, "mandarin"):
		return "中文"
	case strings.Contains(c, "cantonese"):
		return "粤语"
	case strings.Contains(c, "japanese"):
		return "日语"
	case strings.Contains(c, "korean"):
		return "韩语"
	case strings.Contains(c, "french"):
		return "法语"
	case strings.Contains(c, "german"):
		return "德语"
	case strings.Contains(c, "spanish"):
		return "西班牙语"
	case strings.Contains(c, "italian"):
		return "意大利语"
	case strings.Contains(c, "portuguese"):
		return "葡萄牙语"
	case strings.Contains(c, "russian"):
		return "俄语"
	case strings.Contains(c, "arabic"):
		return "阿拉伯语"
	case strings.Contains(c, "hindi"):
		return "印地语"
	case strings.Contains(c, "dutch"):
		return "荷兰语"
	case strings.Contains(c, "polish"):
		return "波兰语"
	case strings.Contains(c, "turkish"):
		return "土耳其语"
	case strings.Contains(c, "swedish"):
		return "瑞典语"
	case strings.Contains(c, "danish"):
		return "丹麦语"
	case strings.Contains(c, "thai"):
		return "泰语"
	case strings.Contains(c, "vietnamese"):
		return "越南语"
	}
	return language
}

// languageZHLower 小写键查找表（惰性初始化）。
var (
	langLowerOnce   sync.Once
	languageZHLower map[string]string
)

func languageLowerMap() map[string]string {
	langLowerOnce.Do(func() {
		m := make(map[string]string, len(languageZH))
		for k, v := range languageZH {
			m[strings.ToLower(k)] = v
		}
		languageZHLower = m
	})
	return languageZHLower
}

var tagSplitRE = regexp.MustCompile(`[, ]+`)

// StationToTrack radio-browser 电台条目 -> 飞牛音乐在线 track VO。
func StationToTrack(st map[string]any) map[string]any {
	nowUnix := time.Now().Unix()
	sid := asStr(st["stationuuid"])
	name := cleanStationName(asStr(st["name"]))
	if name == "" {
		name = "未知电台"
	}
	realGUID := RadioGUID(sid)
	guid := FakeGUID(realGUID)
	ext := extFor(asStr(st["codec"]))
	tags := strings.TrimSpace(asStr(st["tags"]))
	country := strings.TrimSpace(asStr(st["country"]))
	codec := asStr(st["codec"])
	if codec == "" {
		codec = "MP3"
	}
	bitrate := asInt(st["bitrate"])
	favicon := asStr(st["favicon"])
	urlResolved := stationStreamURL(st)

	artist := CountryLabel(country)
	if artist == "" {
		artist = "网络电台"
	}
	title := radioTag + name
	albumName := name
	if bitrate > 0 {
		albumName = name + " · " + codec + " " + strconvBitrate(bitrate) + "kbps"
	}

	artistsList := []map[string]any{{"name": artist, "guid": guid + ":artist"}}
	albumObj := map[string]any{
		"name": albumName, "guid": guid + ":album", "artists": artistsList, "coverId": "radio-" + sid,
	}
	audioSpec := map[string]any{
		"path": "online/radio/" + sid + "." + ext, "format": ext, "codec": ext, "container": ext,
		"duration": 0, "size": 0, "channel": 2, "sampleRate": 44100,
		"bitrate": bitrateOr(bitrate, 128000),
	}
	var genres []map[string]any
	if tags != "" {
		for _, g := range tagSplitRE.Split(tags, -1) {
			if g = strings.TrimSpace(g); g != "" {
				genres = append(genres, map[string]any{"name": g})
			}
		}
	}
	return map[string]any{
		"guid": guid, "id": guid, "title": title, "name": title,
		"artist": artist, "artists": artistsList, "album": albumObj, "albumName": albumName,
		"audioSpec": audioSpec, "duration": 0, "duration_ms": 0, "durationMs": 0,
		"codec": ext, "codecName": ext, "format": ext, "ext": ext,
		"size": 0, "file_size": 0, "coverId": "radio-" + sid,
		"cover_url": favicon, "coverUrl": favicon, "coverURL": favicon,
		"source": "radio", "is_online": true, "isFavorite": false, "isCue": false, "hasLyric": false,
		"genres": genres, "accessStatus": 0,
		"createdAt": nowUnix, "updatedAt": nowUnix,
		"_stream_url": urlResolved, "_real_guid": realGUID, "_codec_name": codec,
	}
}

func strconvBitrate(n int) string {
	return strconv.Itoa(n)
}

func bitrateOr(n, def int) int {
	if n > 0 {
		return n
	}
	return def
}

// SearchToTracks 电台列表 -> track VO 列表。
func SearchToTracks(stations []map[string]any) []map[string]any {
	out := make([]map[string]any, 0, len(stations))
	for _, s := range stations {
		out = append(out, StationToTrack(s))
	}
	return out
}

// LookupStreamURL 按 real guid 反查直播流 URL。
func LookupStreamURL(realGUID string, stations map[string]map[string]any) string {
	if !strings.HasPrefix(realGUID, guidPrefix) {
		return ""
	}
	sid := strings.TrimPrefix(realGUID, guidPrefix)
	if st, ok := stations[sid]; ok {
		return stationStreamURL(st)
	}
	return ""
}

// ForceIPv4URL 把 HTTP 流 URL 的 host 替换为 IPv4，返回 (新 URL, Host header)。
func ForceIPv4URL(rawURL string) (string, string) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "http" {
		return rawURL, ""
	}
	host := u.Hostname()
	if host == "" {
		return rawURL, ""
	}
	ip := ipv4(host)
	if ip == "" || ip == host {
		return rawURL, ""
	}
	port := u.Port()
	netloc := ip
	if port != "" {
		netloc = ip + ":" + port
	}
	u.Host = netloc
	return u.String(), host
}

// HostReachable 判断能否真正连上流服务器（TCP + TLS + HTTP 响应头都通才算）。
func HostReachable(rawURL string, timeout time.Duration) bool {
	u, err := url.Parse(rawURL)
	if err != nil || u.Hostname() == "" {
		return false
	}
	host := u.Hostname()
	port := u.Port()
	if port == "" {
		if u.Scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	path := u.Path
	if path == "" {
		path = "/"
	}
	if u.RawQuery != "" {
		path += "?" + u.RawQuery
	}
	ip := ipv4(host)
	target := ip
	if target == "" {
		target = host
	}
	d := &net.Dialer{Timeout: timeout}
	conn, err := d.Dial("tcp", net.JoinHostPort(target, port))
	if err != nil {
		return false
	}
	defer conn.Close()
	if u.Scheme == "https" {
		tlsConn := tlsClient(conn, host)
		conn = tlsConn
	}
	req := "GET " + path + " HTTP/1.1\r\nHost: " + host + "\r\nRange: bytes=0-1023\r\nUser-Agent: fnradio/1.0\r\nConnection: close\r\n\r\n"
	if _, err := conn.Write([]byte(req)); err != nil {
		return false
	}
	buf := make([]byte, 512)
	conn.SetReadDeadline(time.Now().Add(timeout))
	// 收到任何响应字节（响应头）即算能连
	n, _ := conn.Read(buf)
	return n > 0
}
