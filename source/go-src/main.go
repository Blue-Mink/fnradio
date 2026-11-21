package main

import (
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/Blue-Mink/fnradio/internal/server"
)

func main() {
	var (
		webAddr        = flag.String("web", ":32610", "web listen address (frontend + /rb + /imgproxy)")
		relaySocket    = flag.String("relay-socket", "/var/run/trim_music.socket", "music relay unix socket (takeover target)")
		upstreamSock   = flag.String("upstream-socket", "/var/run/trim_music_upstream.socket", "official music upstream socket")
		chainSock      = flag.String("chain-socket", "/var/run/fnradio_upstream.socket", "chain upstream socket (fnmusic-ext)")
		gatewaySock    = flag.String("gateway-socket", "", "unified gateway unix socket path (empty = disabled)")
		gatewayPrefix  = flag.String("gateway-prefix", "/app/fnradio", "unified gateway URL prefix")
		dataDir        = flag.String("data-dir", "", "data dir (status file, img cache)")
		streamProxy    = flag.String("stream-proxy", os.Getenv("FNRADIO_PROXY"), "proxy URL for live-stream fallback (empty = read proxy-file)")
		proxyFile      = flag.String("proxy-file", "", "science-accel proxy persistence file (proxy.conf), runtime writable")
		relayStateFile = flag.String("relay-state-file", "", "relay enable-state persistence file (relay-enabled.conf)")
		configBaseURL  = flag.String("config-base-url", os.Getenv("FNRADIO_CONFIG_URL"), "online config raw-file base URL (e.g. .../raw/branch/main/); empty=built-in only")
		configCacheDir = flag.String("config-cache-dir", "", "online config cache dir (empty=no disk cache)")
	)
	flag.Parse()

	log.SetFlags(log.LstdFlags)
	srv := server.New(server.Options{
		DataDir:        *dataDir,
		RelaySocket:    *relaySocket,
		UpstreamSock:   *upstreamSock,
		ChainSock:      *chainSock,
		GatewaySock:    *gatewaySock,
		GatewayPrefix:  *gatewayPrefix,
		StreamProxy:    *streamProxy,
		ProxyFile:      *proxyFile,
		RelayStateFile: *relayStateFile,
		ConfigBaseURL:  *configBaseURL,
		ConfigCacheDir: *configCacheDir,
	})

	go func() {
		if err := srv.Run(*webAddr); err != nil {
			log.Printf("server exited: %v", err)
			os.Exit(1)
		}
	}()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT)
	s := <-sig
	log.Printf("fnradio shutting down (signal %v)", s)
	srv.Shutdown()
	log.Printf("fnradio stopped")
	_ = os.Stdout.Sync()
	os.Exit(0)
}
