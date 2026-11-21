// Package server 提供 fnradio 的 HTTP 服务（前端静态 + /rb + /imgproxy + /gr-status），
// 并编排电台中继（internal/relay）与统一网关 sidecar（internal/gwproxy）。
package server

import (
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/Blue-Mink/fnradio/internal/configsrc"
	"github.com/Blue-Mink/fnradio/internal/cover"
	"github.com/Blue-Mink/fnradio/internal/core"
	"github.com/Blue-Mink/fnradio/internal/gwproxy"
	"github.com/Blue-Mink/fnradio/internal/relay"
)

// Options 服务配置。
type Options struct {
	DataDir        string
	RelaySocket    string
	UpstreamSock   string
	ChainSock      string
	GatewaySock    string
	GatewayPrefix  string
	StreamProxy    string
	ProxyFile      string
	RelayStateFile string
	ConfigBaseURL  string // 在线清单裸文件根地址（Gitea raw/branch/main/），空=只用内置默认
	ConfigCacheDir string // 在线清单缓存目录，空=不落盘
}

// Server fnradio 单进程服务。
type Server struct {
	opts Options
	img  *imgProxy
	rl   *relay.Relay
	cfg  *configsrc.Client
}

// New 构造服务。
func New(opts Options) *Server {
	s := &Server{opts: opts}
	s.cfg = &configsrc.Client{
		RawBase:  opts.ConfigBaseURL,
		CacheDir: opts.ConfigCacheDir,
		TTL:      6 * time.Hour,
		Fallback: configsrc.Sources{Radio: append([]string{}, core.RadioSources...), CN: core.CNSourceList()},
	}
	s.img = newImgProxy(opts.DataDir)
	s.rl = relay.New(relay.Options{
		RelaySocket:    opts.RelaySocket,
		UpstreamSock:   opts.UpstreamSock,
		ChainSock:      opts.ChainSock,
		DataDir:        opts.DataDir,
		StreamProxy:    opts.StreamProxy,
		ProxyFile:      opts.ProxyFile,
		RelayStateFile: opts.RelayStateFile,
	})
	return s
}

// Run 启动 HTTP 服务（阻塞）。同时启动中继与网关 sidecar。
func (s *Server) Run(webAddr string) error {
	if s.opts.GatewaySock != "" {
		go func() {
			p := gwproxy.New(s.opts.GatewayPrefix, webAddr)
			if err := p.Run(s.opts.GatewaySock); err != nil {
				log.Printf("gateway: %v", err)
			}
		}()
	}
	if s.opts.RelaySocket != "" {
		go func() {
			if err := s.rl.Run(); err != nil {
				log.Printf("relay: %v", err)
			}
		}()
	}
	srv := &http.Server{Addr: webAddr, Handler: s.handler()}
	log.Printf("fnradio web listening %s", webAddr)
	return srv.ListenAndServe()
}

// Shutdown 优雅退出：恢复官方音乐 socket + 清理自己的 socket 文件。
func (s *Server) Shutdown() {
	s.rl.Shutdown()
}

func (s *Server) handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/rb/", http.StripPrefix("/rb", http.HandlerFunc(s.handleRB)))
	mux.Handle("/imgproxy/", http.HandlerFunc(s.handleImgProxy))
	mux.Handle("/gr-status", http.HandlerFunc(s.handleStatus))
	mux.Handle("/gr-cats", http.HandlerFunc(s.handleCats))
	mux.Handle("/gr-sources", http.HandlerFunc(s.handleSources))
	mux.Handle("/gr-version", http.HandlerFunc(s.handleVersion))
	mux.Handle("/gr-cn", http.HandlerFunc(s.handleCN))
	mux.Handle("/gr-conn", http.HandlerFunc(s.handleConn))
	mux.Handle("/gr-conn/refresh", http.HandlerFunc(s.handleConnRefresh))
	mux.Handle("/gr-conn/auto", http.HandlerFunc(s.handleConnAuto))
	mux.Handle("/gr-proxy", http.HandlerFunc(s.handleProxy))
	mux.Handle("/gr-proxy/test", http.HandlerFunc(s.handleProxyTest))
	mux.Handle("/gr-relay", http.HandlerFunc(s.handleRelay))
	mux.Handle("/gr-default-cover.png", http.HandlerFunc(handleDefaultCover))
	mux.Handle("/", http.HandlerFunc(s.handleStatic))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// imgproxy 参数含 https:// 双斜杠（解码后落在 Path 里）。ServeMux 会
		// cleanPath 折叠 // 并 307 重定向（Location 丢网关前缀 → 图标加载失败），
		// 顶层优先分发避开该行为；EscapedPath 保留 %2F 原样。
		if strings.HasPrefix(r.URL.EscapedPath(), "/imgproxy/") {
			s.handleImgProxy(w, r)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// handleDefaultCover 无台标默认封面：与飞牛音乐侧同源的粗线广播塔 PNG。
func handleDefaultCover(w http.ResponseWriter, r *http.Request) {
	data := cover.DefaultCoverPNG()
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
