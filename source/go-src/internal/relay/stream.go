package relay

import (
	"context"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Blue-Mink/fnradio/internal/core"
	"github.com/Blue-Mink/fnradio/internal/cover"
)

// handleStream 直播流：guid 反解 → 电台流代理（成功流式 / 失败 302）。
func (r *Relay) handleStream(w http.ResponseWriter, req *http.Request) {
	q := req.URL.Query()
	rawGUID := firstNonEmpty(q.Get("guid"), q.Get("id"), q.Get("trackId"))
	if rawGUID == "" {
		// subpath 当 guid
		p := strings.TrimPrefix(req.URL.Path, "/music/api/v1/track/stream")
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
		writeJSON(w, http.StatusNotFound, map[string]any{"code": 99999, "msg": "STATION NOT FOUND", "data": nil})
		return
	}
	streamURL := core.StationStreamURL(station)
	if streamURL == "" {
		writeJSON(w, http.StatusBadGateway, map[string]any{"code": 99999, "msg": "NO STREAM URL", "data": nil})
		return
	}
	r.proxyLiveStream(w, req, streamURL)
}

func (r *Relay) knownSids() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, 0, len(r.stations))
	for sid := range r.stations {
		out = append(out, sid)
	}
	return out
}

func (r *Relay) loadStationOverrides() {}

// streamClient 直播流客户端（IPv4 直连，长读超时，不走系统代理）。
var streamClient = &http.Client{
	Timeout: 0, // 直播流持续，无总超时
	Transport: &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			d := &net.Dialer{Timeout: 6 * time.Second}
			return d.DialContext(ctx, "tcp4", addr)
		},
		ResponseHeaderTimeout: 12 * time.Second,
	},
}

// proxyLiveStream 流式代理直播流：先 NAS 直连，失败走代理，都失败 302 回退。
func (r *Relay) proxyLiveStream(w http.ResponseWriter, req *http.Request, streamURL string) {
	host := core.StreamHost(streamURL)

	// 尝试 1：NAS 直连（IPv4 强制）
	if r.streamOnce(w, req, streamURL, streamClient, true) {
		r.conn.record(host, true)
		return
	}

	// 尝试 2：代理拉流（NAS 中转、同源返回，避免 302 回退到跨域流被飞牛音乐 COEP 拦截）
	if client := r.currentProxyClient(); client != nil {
		if r.streamOnce(w, req, streamURL, client, false) {
			r.conn.record(host, true)
			return
		}
	}

	r.conn.record(host, false)
	log.Printf("live stream open failed %s — 302 redirect", streamURL)
	http.Redirect(w, req, streamURL, http.StatusFound)
}

// streamOnce 用指定 client 拉一次直播流；成功则流式写出并返回 true，失败返回 false。
// forceIPv4 为 true 时把 host 换成 IPv4 直连（规避 IPv6 出站黑洞），代理路径则用原始 URL。
func (r *Relay) streamOnce(w http.ResponseWriter, req *http.Request, streamURL string, client *http.Client, forceIPv4 bool) bool {
	target := streamURL
	hostHdr := ""
	if forceIPv4 {
		target, hostHdr = core.ForceIPv4URL(streamURL)
	}
	outReq, err := http.NewRequestWithContext(req.Context(), "GET", target, nil)
	if err != nil {
		return false
	}
	outReq.Header.Set("Accept-Encoding", "identity")
	outReq.Header.Set("User-Agent", "fnradio/1.0")
	if hostHdr != "" {
		outReq.Host = hostHdr
	}
	resp, err := client.Do(outReq)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return false
	}
	ct := resp.Header.Get("Content-Type")
	if ct == "" {
		ct = "audio/mpeg"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Accept-Ranges", "none")
	w.WriteHeader(http.StatusOK)
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	_, _ = io.Copy(w, resp.Body)
	return true
}

// handleStaticCover 电台封面代理。
func (r *Relay) handleStaticCover(w http.ResponseWriter, req *http.Request) {
	coverID := strings.TrimSpace(req.URL.Query().Get("coverId"))
	switch {
	case coverID == HotCoverID:
		writeCover(w, cover.HotCoverPNG())
	case coverID == TagCoverID || strings.HasPrefix(coverID, TagCoverID+"-"):
		writeCover(w, cover.TagCoverPNG(strings.TrimPrefix(coverID, TagCoverID+"-")))
	case coverID == LanguageCoverID || strings.HasPrefix(coverID, LanguageCoverID+"-"):
		writeCover(w, cover.LanguageCoverPNG(strings.TrimPrefix(coverID, LanguageCoverID+"-")))
	case strings.HasPrefix(coverID, CNCoverID+"-"):
		writeCover(w, cover.CNGroupCoverPNG(strings.TrimPrefix(coverID, CNCoverID+"-")))
	case strings.HasPrefix(coverID, FlagCoverPrefix):
		r.handleFlagCover(w, req, strings.TrimPrefix(coverID, FlagCoverPrefix))
	case strings.HasPrefix(coverID, "radio-"):
		r.handleFavicon(w, strings.TrimPrefix(coverID, "radio-"))
	default:
		r.forward(w, req)
	}
}

func writeCover(w http.ResponseWriter, png []byte) {
	if png == nil {
		png = cover.DefaultCoverPNG()
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write(png)
}

// 国旗缓存。
var (
	flagCacheMu sync.Mutex
	flagCache   = map[string][]byte{}
	flagFail    = map[string]time.Time{}
)

const (
	flagFailTTL = 5 * time.Minute
	flagTimeout = 5 * time.Second
)

// handleFlagCover 下载 circle-flags SVG → gosvg 渲染 → 合成透明底封面。
func (r *Relay) handleFlagCover(w http.ResponseWriter, req *http.Request, cc string) {
	cc = strings.ToLower(cc)
	flagCacheMu.Lock()
	if png, ok := flagCache[cc]; ok {
		flagCacheMu.Unlock()
		writeCover(w, cover.FlagCoverPNG(png))
		return
	}
	if ts, ok := flagFail[cc]; ok && time.Since(ts) < flagFailTTL {
		flagCacheMu.Unlock()
		writeCover(w, cover.DefaultCoverPNG())
		return
	}
	flagCacheMu.Unlock()

	png := r.fetchFlagSVG(cc)
	flagCacheMu.Lock()
	if len(png) > 0 {
		flagCache[cc] = png
	} else {
		flagFail[cc] = time.Now()
	}
	flagCacheMu.Unlock()

	if len(png) == 0 {
		writeCover(w, cover.DefaultCoverPNG())
		return
	}
	writeCover(w, cover.FlagCoverPNG(png))
}

var flagClient = &http.Client{Timeout: flagTimeout, Transport: &http.Transport{Proxy: nil}}

func (r *Relay) fetchFlagSVG(cc string) []byte {
	resp, err := flagClient.Get(FlagCDN + "/" + cc + ".svg")
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	svg, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return cover.RenderFlagSVG(svg)
}

// favicon 缓存。
var (
	faviconOkMu sync.Mutex
	faviconOk   = map[string][]byte{}
	faviconFail = map[string]time.Time{}
)

const (
	faviconOkTTL   = 24 * time.Hour
	faviconFailTTL = 5 * time.Minute
	faviconTimeout = 4 * time.Second
)

var faviconClient = &http.Client{Timeout: faviconTimeout, Transport: &http.Transport{Proxy: nil}}

// handleFavicon 电台台标代理（缓存 + 默认图兜底）。
func (r *Relay) handleFavicon(w http.ResponseWriter, sid string) {
	faviconOkMu.Lock()
	if data, ok := faviconOk[sid]; ok {
		faviconOkMu.Unlock()
		writeCover(w, data)
		return
	}
	if ts, ok := faviconFail[sid]; ok && time.Since(ts) < faviconFailTTL {
		faviconOkMu.Unlock()
		writeCover(w, cover.DefaultCoverPNG())
		return
	}
	faviconOkMu.Unlock()

	r.mu.Lock()
	station := r.stations[sid]
	r.mu.Unlock()
	favicon := ""
	if station != nil {
		favicon = core.AsStr(station["favicon"])
	}
	if favicon == "" {
		faviconOkMu.Lock()
		faviconFail[sid] = time.Now()
		faviconOkMu.Unlock()
		writeCover(w, cover.DefaultCoverPNG())
		return
	}
	resp, err := faviconClient.Get(favicon)
	if err != nil || resp.StatusCode != http.StatusOK {
		faviconOkMu.Lock()
		faviconFail[sid] = time.Now()
		faviconOkMu.Unlock()
		writeCover(w, cover.DefaultCoverPNG())
		return
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if len(data) == 0 {
		faviconOkMu.Lock()
		faviconFail[sid] = time.Now()
		faviconOkMu.Unlock()
		writeCover(w, cover.DefaultCoverPNG())
		return
	}
	faviconOkMu.Lock()
	faviconOk[sid] = data
	faviconOkMu.Unlock()
	writeCover(w, data)
}
