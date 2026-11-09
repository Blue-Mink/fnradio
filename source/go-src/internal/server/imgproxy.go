package server

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// imgProxy 跨域封面图片中转（磁盘缓存 30 天 + SSRF 防护）。
type imgProxy struct {
	dir string
}

func newImgProxy(dataDir string) *imgProxy {
	return &imgProxy{dir: dataDir}
}

func (p *imgProxy) cacheDir() string {
	if p.dir == "" {
		return ""
	}
	return filepath.Join(p.dir, "imgcache")
}

// handleImgProxy 处理 /imgproxy/<encodeURIComponent(url)>。
func (s *Server) handleImgProxy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	esc := r.URL.EscapedPath()
	raw := strings.TrimPrefix(esc, "/imgproxy/")
	target, err := url.QueryUnescape(raw)
	if err != nil || !isSafeURL(target) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	// 磁盘缓存命中
	if s.img.dir != "" {
		if data, ok := s.img.readCache(target); ok {
			w.Header().Set("Content-Type", contentTypeFromURL(target))
			w.Header().Set("Cache-Control", "public, max-age=2592000")
			w.Header().Set("X-GR-Accel", "img")
			_, _ = w.Write(data)
			return
		}
	}
	data, ct := fetchImage(target)
	if data == nil {
		http.Error(w, "bad gateway", http.StatusBadGateway)
		return
	}
	if s.img.dir != "" {
		s.img.writeCache(target, data)
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "public, max-age=2592000")
	w.Header().Set("X-GR-Accel", "img")
	_, _ = w.Write(data)
}

func contentTypeFromURL(u string) string {
	ext := strings.ToLower(filepath.Ext(u))
	switch ext {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".svg":
		return "image/svg+xml"
	}
	return "image/jpeg"
}

func (p *imgProxy) cachePath(target string) string {
	h := sha256.Sum256([]byte(target))
	return filepath.Join(p.cacheDir(), hex.EncodeToString(h[:])+".img")
}

func (p *imgProxy) readCache(target string) ([]byte, bool) {
	path := p.cachePath(target)
	st, err := os.Stat(path)
	if err != nil {
		return nil, false
	}
	if time.Since(st.ModTime()) > 30*24*time.Hour {
		return nil, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	return data, true
}

func (p *imgProxy) writeCache(target string, data []byte) {
	if err := os.MkdirAll(p.cacheDir(), 0o755); err != nil {
		return
	}
	_ = os.WriteFile(p.cachePath(target), data, 0o644)
}

var imgHTTP = &http.Client{Timeout: 12 * time.Second, Transport: &http.Transport{Proxy: nil}}

func fetchImage(target string) ([]byte, string) {
	req, err := http.NewRequest("GET", target, nil)
	if err != nil {
		return nil, ""
	}
	req.Header.Set("User-Agent", "fnradio/1.0")
	req.Header.Set("Referer", "")
	resp, err := imgHTTP.Do(req)
	if err != nil {
		log.Printf("imgproxy fetch %s: %v", target, err)
		return nil, ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, ""
	}
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	ct := resp.Header.Get("Content-Type")
	if ct == "" {
		ct = contentTypeFromURL(target)
	}
	return data, ct
}

// isSafeURL SSRF 防护：只允许 http/https，拒绝内网/保留/本地地址。
func isSafeURL(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	host := u.Hostname()
	if host == "" {
		return false
	}
	lower := strings.ToLower(host)
	if lower == "localhost" || lower == "0.0.0.0" {
		return false
	}
	if strings.HasSuffix(lower, ".local") || strings.HasSuffix(lower, ".localdomain") ||
		strings.HasSuffix(lower, ".internal") || strings.HasSuffix(lower, ".intranet") ||
		strings.HasSuffix(lower, ".lan") {
		return false
	}
	ip := net.ParseIP(host)
	if ip == nil {
		// 域名，DNS 解析后复检（防 DNS rebinding 到内网）。
		if addrs, err := net.LookupIP(host); err == nil {
			for _, a := range addrs {
				if isPrivateIP(a) {
					return false
				}
			}
		}
		return true
	}
	return !isPrivateIP(ip)
}

func isPrivateIP(ip net.IP) bool {
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
		return true
	}
	// CGNAT 100.64.0.0/10
	if v4 := ip.To4(); v4 != nil {
		return v4[0] == 100 && v4[1] >= 64 && v4[1] <= 127
	}
	return false
}
