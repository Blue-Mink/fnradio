// Package relay 实现「世界之声 → 飞牛音乐」中继（unix socket 接管 + 虚拟歌单注入）。
package relay

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Blue-Mink/fnradio/internal/takeover"
)

// 常量（对齐 Python radio_relay.py）。
const (
	VirtualPlaylistGUID = "fnradio"
	VirtualPlaylistName = "世界之声"
	HotPlaylistName     = "世界之声 · 热门"
	CountryGUIDPrefix   = "fnradio-"
	HotLimit            = 1000
	CountryTopN         = 12
	CountryLimit        = 200
	HotCoverID          = "radio-hot"
	FlagCoverPrefix     = "radio-flag-"
	FlagCDN             = "https://cdn.jsdelivr.net/gh/hatscripts/circle-flags/flags"
	TagTopN             = 24
	TagLimit            = 200
	TagGUIDPrefix       = "fnradio-tag-"
	TagCoverID          = "radio-tag"
	TagMinCount         = 30
	LanguageTopN        = 16
	LanguageLimit       = 200
	LanguageGUIDPrefix  = "fnradio-lang-"
	LanguageCoverID     = "radio-lang"
	LanguageMinCount    = 30
	CNGUIDPrefix        = "fnradio-cn-"
	CNCoverID           = "radio-cn"
)

// PinnedCountries 始终建分类歌单的国家/地区。
var PinnedCountries = map[string]bool{
	"CN": true, "TW": true, "HK": true, "MO": true, "JP": true, "KR": true, "SG": true,
	"MY": true, "TH": true, "ID": true, "VN": true, "PH": true, "IN": true,
}

// PinnedTags 始终建分类歌单的流派白名单（英文 -> 中文）。
var PinnedTags = []struct{ En, Zh string }{
	{"jazz", "爵士"}, {"classical", "古典"}, {"rock", "摇滚"}, {"pop", "流行"},
	{"news", "新闻"}, {"talk", "谈话"}, {"electronic", "电子"}, {"dance", "舞曲"},
	{"country", "乡村"}, {"metal", "金属"}, {"blues", "布鲁斯"}, {"reggae", "雷鬼"},
	{"latin", "拉丁"}, {"hip hop", "嘻哈"}, {"rap", "说唱"}, {"folk", "民谣"},
	{"ambient", "氛围"}, {"soul", "灵魂"}, {"funk", "放克"}, {"gospel", "福音"},
	{"christian", "基督教"}, {"oldies", "怀旧"}, {"world", "世界音乐"},
	{"opera", "歌剧"}, {"salsa", "萨尔萨"}, {"edm", "电子舞曲"}, {"indie", "独立"},
	{"punk", "朋克"},
}

// Options 中继配置。
type Options struct {
	RelaySocket    string
	UpstreamSock   string
	ChainSock      string
	DataDir        string
	StationFile    string
	StreamProxy    string // 直播流代理回退：代理地址（空 = 读 ProxyFile / 禁用）
	ProxyFile      string // 科学加速持久化文件（proxy.conf），运行时可写
	RelayStateFile string // 中继开关持久化文件（relay-enabled.conf，内容 "0"/"1"）
}

// Relay 中继实例。
type Relay struct {
	opts     Options
	upstream *http.Client

	mu       sync.Mutex
	stations map[string]map[string]any // stationuuid -> station（stream 反查）

	// 热门电台缓存
	hotMu      sync.Mutex
	hotList    []map[string]any
	hotTS      time.Time
	radioCount int

	// 国家/标签/语言缓存
	ctMu           sync.Mutex
	countries      []map[string]any
	countriesTS    time.Time
	tags           []map[string]any
	tagsTS         time.Time
	decades        []map[string]any
	decadesTS      time.Time
	languages      []map[string]any
	languagesTS    time.Time
	ctStations     map[string][]map[string]any
	ctStationsTS   map[string]time.Time
	tagStations    map[string][]map[string]any
	tagStationsTS  map[string]time.Time
	langStations   map[string][]map[string]any
	langStationsTS map[string]time.Time

	// 连通性
	conn         connTrack
	connAuto     bool
	connAutoMu   sync.Mutex
	connAutoFile string

	statusPath string

	// 科学加速：直播流代理（proxy.go 管理运行时热更新）
	proxyMu      sync.Mutex
	proxyClient  *http.Client // nil = 未启用
	proxyEnabled bool
	proxyURL     string

	lnMu sync.Mutex
	ln   net.Listener

	// 自愈：定期检测 target 是否被官方抢回，是则重新接管 + rebind。
	healStop chan struct{}

	// 中继开关（同步到飞牛音乐）：false = 关闭接管、恢复官方 socket。
	relayEnabledMu sync.Mutex
	relayEnabled   bool
	relayStateFile string
}

// New 构造中继。
func New(opts Options) *Relay {
	transport := &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			d := &net.Dialer{}
			return d.DialContext(ctx, "unix", opts.UpstreamSock)
		},
		MaxIdleConnsPerHost: 8,
	}
	r := &Relay{
		opts:           opts,
		upstream:       &http.Client{Transport: transport, Timeout: 30 * time.Second},
		stations:       map[string]map[string]any{},
		ctStations:     map[string][]map[string]any{},
		ctStationsTS:   map[string]time.Time{},
		tagStations:    map[string][]map[string]any{},
		tagStationsTS:  map[string]time.Time{},
		langStations:   map[string][]map[string]any{},
		langStationsTS: map[string]time.Time{},
		relayStateFile: opts.RelayStateFile,
		relayEnabled:   true,
	}
	if opts.RelayStateFile != "" {
		r.relayEnabled = r.loadRelayEnabled()
	}
	if opts.DataDir != "" {
		r.statusPath = opts.DataDir + "/relay-status.json"
		r.initConnAuto()
	}
	if opts.StreamProxy != "" {
		if client, err := buildProxyClient(opts.StreamProxy); err == nil {
			r.proxyMu.Lock()
			r.proxyClient = client
			r.proxyEnabled = true
			r.proxyURL = strings.TrimSpace(opts.StreamProxy)
			r.proxyMu.Unlock()
		} else {
			log.Printf("relay: invalid stream proxy %q ignored: %v", opts.StreamProxy, err)
		}
	}
	if opts.StreamProxy == "" {
		r.loadPersistedProxy() // flag 未给则读 proxy.conf
	}
	return r
}

// Handler 返回中继的 HTTP 处理链。
func (r *Relay) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", r.dispatch)
	return mux
}

// Run 接管 socket 并启动 HTTP 服务（阻塞）。
func (r *Relay) Run() error {
	r.healStop = make(chan struct{})

	// 关闭状态下不接管：恢复官方音乐，中继 socket 不服务。
	if r.isEnabled() {
		r.takeoverAndBind()
	} else {
		log.Printf("relay: disabled at startup, skipping takeover")
	}

	// 后台预热 + 状态落盘 + 自愈 + 连通性自动监测
	go r.warm()
	go r.statusLoop()
	go r.selfHealLoop()
	go r.connLoop()

	// 用可替换 listener 的循环：self-heal rebind 关闭旧 listener 后，Serve 返回，
	// 循环重新拿新 listener 继续服务。
	for {
		ln := r.currentListener()
		if ln == nil {
			select {
			case <-r.healStop:
				return nil
			case <-time.After(200 * time.Millisecond):
			}
			continue
		}
		srv := &http.Server{Handler: r.Handler()}
		err := srv.Serve(ln)
		if isClosedErr(err) {
			select {
			case <-r.healStop:
				return nil
			default:
				continue // listener 被 rebind 关闭，重拿新 listener
			}
		}
		return err
	}
}

// takeoverAndBind 执行接管并绑定 relay socket（初始与 rebind 共用）。
func (r *Relay) takeoverAndBind() {
	res, err := takeover.Takeover(r.opts.RelaySocket, r.opts.UpstreamSock, r.opts.ChainSock)
	if err != nil {
		log.Printf("relay: takeover failed: %v (continue binding anyway)", err)
	} else {
		log.Printf("relay: takeover result=%s", res)
	}
	r.bindListener()
}

// bindListener 关闭旧 listener、清理并重新绑定 relay socket。
func (r *Relay) bindListener() {
	_ = removeSocket(r.opts.RelaySocket)
	ln, err := net.Listen("unix", r.opts.RelaySocket)
	if err != nil {
		log.Printf("relay: listen failed: %v", err)
		return
	}
	// 关键：禁止 Close 时按路径 unlink。Go 的 UnixListener 默认 unlinkOnClose=true，
	// 会按「路径」删文件——一旦 relay 被官方顶掉（relay listener 变孤儿、路径被官方占用），
	// Close 会误删官方的新 socket 文件。改为显式管理（只在确认是自己的 inode 时才删）。
	if ul, ok := ln.(*net.UnixListener); ok {
		ul.SetUnlinkOnClose(false)
	}
	_ = chmodSocket(r.opts.RelaySocket)
	r.lnMu.Lock()
	r.ln = ln
	r.lnMu.Unlock()
	log.Printf("relay: listening on %s", r.opts.RelaySocket)
}

func (r *Relay) currentListener() net.Listener {
	if !r.isEnabled() {
		return nil
	}
	r.lnMu.Lock()
	defer r.lnMu.Unlock()
	return r.ln
}

// selfHealLoop 定期检测 target 是否被官方抢回，是则重新接管 + rebind。
func (r *Relay) selfHealLoop() {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.healStop:
			return
		case <-ticker.C:
			r.healOnce()
		}
	}
}

// healOnce 单次自愈检测。
func (r *Relay) healOnce() {
	if !r.isEnabled() {
		return // 用户关闭中继：不自愈、不重新接管
	}
	snap := takeover.SnapshotOf(r.opts.RelaySocket)
	switch snap.Kind {
	case takeover.KindOfficial:
		log.Printf("relay: self-heal: official reclaimed target (pid=%d), re-taking over", snap.PID)
		r.rebind()
	case takeover.KindAbsent, takeover.KindStale, takeover.KindUnknown:
		// target 失效/被删（如 relay 自己的 socket 文件被官方顶掉后变孤儿），重新接管 + 绑定。
		log.Printf("relay: self-heal: target is %s, rebinding", snap.Kind)
		r.rebind()
	case takeover.KindFnradio:
		// 正常：target 是自己。
	default:
		// foreign / fnmusic-ext 等，保持 fail-closed，不动。
	}
}

// rebind 重新接管并换绑 listener（不退出进程）。
func (r *Relay) rebind() {
	r.lnMu.Lock()
	oldLn := r.ln
	r.ln = nil
	r.lnMu.Unlock()
	if oldLn != nil {
		_ = oldLn.Close()
	}
	r.takeoverAndBind()
}

// ---------- 中继开关（同步到飞牛音乐） ----------

func (r *Relay) isEnabled() bool {
	r.relayEnabledMu.Lock()
	defer r.relayEnabledMu.Unlock()
	return r.relayEnabled
}

// RelayEnabled 返回当前中继开关状态。
func (r *Relay) RelayEnabled() bool { return r.isEnabled() }

// SetRelayEnabled 打开/关闭中继（同步到飞牛音乐）。
// true：接管官方 socket，飞牛音乐显示世界之声；false：恢复官方 socket，飞牛音乐恢复原样。
func (r *Relay) SetRelayEnabled(enabled bool) error {
	r.relayEnabledMu.Lock()
	changed := r.relayEnabled != enabled
	r.relayEnabled = enabled
	r.relayEnabledMu.Unlock()
	if !changed {
		return nil
	}
	r.persistRelayEnabled()
	if enabled {
		r.takeoverAndBind()
		log.Printf("relay: enabled")
	} else {
		r.disableRelay()
	}
	return nil
}

// disableRelay 关闭接管：关 listener + 恢复官方 socket。
func (r *Relay) disableRelay() {
	r.lnMu.Lock()
	oldLn := r.ln
	r.ln = nil
	r.lnMu.Unlock()
	if oldLn != nil {
		_ = oldLn.Close()
	}
	snap := takeover.SnapshotOf(r.opts.RelaySocket)
	if snap.Kind == takeover.KindFnradio {
		_ = os.Remove(r.opts.RelaySocket)
	}
	if res, err := takeover.Restore(r.opts.RelaySocket, r.opts.UpstreamSock, r.opts.ChainSock); err != nil {
		log.Printf("relay: disable restore failed: %v", err)
	} else {
		log.Printf("relay: disabled (restore=%s)", res)
	}
}

func (r *Relay) persistRelayEnabled() {
	if r.relayStateFile == "" {
		return
	}
	dir := filepath.Dir(r.relayStateFile)
	_ = os.MkdirAll(dir, 0o755)
	val := "1"
	if !r.isEnabled() {
		val = "0"
	}
	_ = os.WriteFile(r.relayStateFile, []byte(val), 0o600)
}

// loadRelayEnabled 启动时读取持久化开关（默认启用）。
func (r *Relay) loadRelayEnabled() bool {
	data, err := os.ReadFile(r.relayStateFile)
	if err != nil {
		return true
	}
	return strings.TrimSpace(string(data)) != "0"
}

func isClosedErr(err error) bool {
	if err == nil || errors.Is(err, net.ErrClosed) {
		return true
	}
	return strings.Contains(err.Error(), "use of closed network connection")
}

// Shutdown 优雅退出：停自愈 → 关 listener → 只在 target 是自己时才删文件 → 恢复官方 socket。
func (r *Relay) Shutdown() {
	if r.healStop != nil {
		close(r.healStop)
	}
	// 先判断 target 归属：只在是自己（fnradio）时才删，否则误删官方/外来 socket 文件。
	snap := takeover.SnapshotOf(r.opts.RelaySocket)
	r.lnMu.Lock()
	ln := r.ln
	r.lnMu.Unlock()
	if ln != nil {
		_ = ln.Close()
	}
	if snap.Kind == takeover.KindFnradio {
		_ = os.Remove(r.opts.RelaySocket)
	}
	if res, err := takeover.Restore(r.opts.RelaySocket, r.opts.UpstreamSock, r.opts.ChainSock); err != nil {
		log.Printf("relay: restore failed: %v", err)
	} else {
		log.Printf("relay: restore result=%s", res)
	}
}

func removeSocket(path string) error {
	if st, err := os.Lstat(path); err == nil && st.Mode()&os.ModeSocket != 0 {
		return os.Remove(path)
	}
	return nil
}

func chmodSocket(path string) error { return os.Chmod(path, 0o666) }

// dispatch 路由分发：拦截 vs 透传。
func (r *Relay) dispatch(w http.ResponseWriter, req *http.Request) {
	p := req.URL.Path
	switch {
	case p == "/_ext/livez" || p == "/_ext/healthz":
		writeJSON(w, http.StatusOK, map[string]any{"service": "fnradio", "status": "ok"})
	case p == "/_ext/status":
		writeJSON(w, http.StatusOK, r.StatusSnapshot())
	case strings.HasPrefix(p, "/music/api/v1/playlist/list"):
		r.handlePlaylistList(w, req)
	case strings.HasPrefix(p, "/music/api/v1/playlist/detail"):
		r.handlePlaylistDetail(w, req)
	case strings.HasPrefix(p, "/music/api/v1/track/playlist-detail/list"):
		r.handlePlaylistDetailList(w, req)
	case strings.HasPrefix(p, "/music/api/v1/static/cover"):
		r.handleStaticCover(w, req)
	case strings.HasPrefix(p, "/music/api/v1/search/track"):
		r.handleSearchTrack(w, req)
	case strings.HasPrefix(p, "/music/api/v1/track/stream"):
		r.handleStream(w, req)
	case strings.HasPrefix(p, "/music/api/v1/track/metadata"):
		r.handleMetadata(w, req)
	default:
		r.forward(w, req)
	}
}

// forward 原样透传官方 upstream。
func (r *Relay) forward(w http.ResponseWriter, req *http.Request) {
	body, _ := io.ReadAll(req.Body)
	path := req.URL.Path
	if req.URL.RawQuery != "" {
		path += "?" + req.URL.RawQuery
	}
	outReq, err := http.NewRequestWithContext(req.Context(), req.Method, "http://unix"+path, strings.NewReader(string(body)))
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	copyHeaders(outReq.Header, req.Header)
	resp, err := r.upstream.Do(outReq)
	if err != nil {
		http.Error(w, "bad gateway", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	copyHeaders(w.Header(), resp.Header)
	w.Header().Del("Content-Length")
	w.WriteHeader(resp.StatusCode)
	if resp.StatusCode != http.StatusNoContent {
		_, _ = io.Copy(w, resp.Body)
	}
}

// forwardRaw 透传官方，返回原始 body、状态码与响应头。
func (r *Relay) forwardRaw(req *http.Request) ([]byte, int, http.Header) {
	body, _ := io.ReadAll(req.Body)
	path := req.URL.Path
	if req.URL.RawQuery != "" {
		path += "?" + req.URL.RawQuery
	}
	outReq, err := http.NewRequestWithContext(req.Context(), req.Method, "http://unix"+path, strings.NewReader(string(body)))
	if err != nil {
		return nil, http.StatusBadRequest, nil
	}
	copyHeaders(outReq.Header, req.Header)
	resp, err := r.upstream.Do(outReq)
	if err != nil {
		return nil, http.StatusBadGateway, nil
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	return b, resp.StatusCode, resp.Header
}

// hopByHop 需要剥离的逐跳头。
var hopByHop = map[string]bool{
	"connection": true, "keep-alive": true, "proxy-authenticate": true,
	"proxy-authorization": true, "te": true, "trailers": true,
	"transfer-encoding": true, "upgrade": true, "host": true, "content-length": true,
}

// authHeaders 透传官方时需保留的鉴权头。
var authHeaders = []string{"cookie", "authorization", "x-trim-music-temp-token", "authx"}

func copyHeaders(dst, src http.Header) {
	for k, vs := range src {
		lk := strings.ToLower(k)
		if hopByHop[lk] {
			continue
		}
		for _, v := range vs {
			dst.Add(k, v)
		}
	}
	dst.Set("Accept-Encoding", "identity")
	for _, k := range authHeaders {
		if v := src.Get(k); v != "" {
			dst.Set(k, v)
		}
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
