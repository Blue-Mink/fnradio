package relay

// 科学加速：直播流代理（运行时可热更新 + 持久化 + 连通性测试）。
//
// 支持 http / https / socks4 / socks4a / socks5 / socks5h（socks5h/socks4a
// 由代理远端解析域名）。地址仅在本机使用，不会外发。

import (
	"context"
	"encoding/binary"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// proxySchemes 允许的代理协议。
var proxySchemes = map[string]bool{
	"http": true, "https": true,
	"socks4": true, "socks4a": true,
	"socks5": true, "socks5h": true,
}

// ProxyInfo 当前代理状态（/gr-proxy）。
type ProxyInfo struct {
	Enabled bool   `json:"enabled"`
	URL     string `json:"url"`
}

// buildProxyClient 按代理地址构造 HTTP 客户端（直播流用，无总超时）。
func buildProxyClient(raw string) (*http.Client, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, fmt.Errorf("代理地址为空")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("代理地址无法解析: %v", err)
	}
	scheme := strings.ToLower(u.Scheme)
	if !proxySchemes[scheme] {
		return nil, fmt.Errorf("不支持的协议 %q（支持 http/https/socks4/socks4a/socks5/socks5h）", u.Scheme)
	}
	if u.Host == "" {
		return nil, fmt.Errorf("代理地址缺少主机（如 %s://127.0.0.1:1080）", scheme)
	}
	tr := &http.Transport{
		ResponseHeaderTimeout: 12 * time.Second,
	}
	switch scheme {
	case "http", "https":
		tr.Proxy = http.ProxyURL(u)
		tr.ForceAttemptHTTP2 = true
	default: // socks4/4a/5/5h
		remoteDNS := scheme == "socks5h" || scheme == "socks4a"
		tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, portS, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			port, err := strconv.Atoi(portS)
			if err != nil || port <= 0 || port > 65535 {
				return nil, fmt.Errorf("目标端口无效: %q", portS)
			}
			return socksDial(ctx, u, host, port, remoteDNS)
		}
	}
	return &http.Client{Timeout: 0, Transport: tr}, nil
}

// socksDial 经 SOCKS 代理建立到 host:port 的连接（握手 + CONNECT）。
func socksDial(ctx context.Context, u *url.URL, host string, port int, remoteDNS bool) (net.Conn, error) {
	d := &net.Dialer{Timeout: 8 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", u.Host)
	if err != nil {
		return nil, fmt.Errorf("连代理失败: %v", err)
	}
	deadline := time.Now().Add(10 * time.Second)
	_ = conn.SetDeadline(deadline)
	scheme := strings.ToLower(u.Scheme)
	if scheme == "socks5" || scheme == "socks5h" {
		err = socks5Connect(conn, u, host, port, remoteDNS)
	} else {
		err = socks4Connect(conn, u, host, port, remoteDNS)
	}
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	_ = conn.SetDeadline(time.Time{}) // 直播流长连接，清超时
	return conn, nil
}

func socks5Connect(conn net.Conn, u *url.URL, host string, port int, remoteDNS bool) error {
	// 1. 方法协商
	var greeting []byte
	if u.User != nil {
		greeting = []byte{0x05, 0x01, 0x02} // 用户名/密码
	} else {
		greeting = []byte{0x05, 0x01, 0x00}
	}
	if _, err := conn.Write(greeting); err != nil {
		return err
	}
	rsp := make([]byte, 2)
	if _, err := ioReadFull(conn, rsp); err != nil {
		return fmt.Errorf("代理无响应: %v", err)
	}
	if rsp[0] != 0x05 {
		return fmt.Errorf("不是 SOCKS5 代理")
	}
	switch rsp[1] {
	case 0x00:
	case 0x02:
		if u.User == nil {
			return fmt.Errorf("代理要求用户名/密码认证")
		}
		user := u.User.Username()
		pass, _ := u.User.Password()
		auth := append([]byte{0x01, byte(len(user))}, user...)
		auth = append(auth, byte(len(pass)))
		auth = append(auth, pass...)
		if _, err := conn.Write(auth); err != nil {
			return err
		}
		ares := make([]byte, 2)
		if _, err := ioReadFull(conn, ares); err != nil {
			return err
		}
		if ares[1] != 0x00 {
			return fmt.Errorf("代理认证失败")
		}
	default:
		return fmt.Errorf("代理拒绝了连接方式")
	}

	// 2. CONNECT：socks5h 走远端解析（发域名），socks5 本地解析发 IP
	atyp := byte(0x03)
	var addrBytes []byte
	if !remoteDNS {
		if ip := net.ParseIP(host); ip != nil {
			if v4 := ip.To4(); v4 != nil {
				atyp, addrBytes = 0x01, v4
			} else {
				atyp, addrBytes = 0x04, ip
			}
		} else if r, err := net.DefaultResolver.LookupIPAddr(context.Background(), host); err == nil && len(r) > 0 {
			if v4 := r[0].IP.To4(); v4 != nil {
				atyp, addrBytes = 0x01, v4
			} else {
				atyp, addrBytes = 0x04, r[0].IP
			}
		}
	}
	if addrBytes == nil { // 域名（远端解析 / 解析失败兜底）
		if len(host) > 255 {
			return fmt.Errorf("主机名过长")
		}
		addrBytes = []byte(host)
	}
	req := []byte{0x05, 0x01, 0x00, atyp, byte(len(addrBytes))}
	req = append(req, addrBytes...)
	var pb [2]byte
	binary.BigEndian.PutUint16(pb[:], uint16(port))
	req = append(req, pb[:]...)
	if _, err := conn.Write(req); err != nil {
		return err
	}
	head := make([]byte, 4)
	if _, err := ioReadFull(conn, head); err != nil {
		return err
	}
	if head[1] != 0x00 {
		return fmt.Errorf("代理连接失败（SOCKS5 REP=0x%02x）", head[1])
	}
	// 消费 BND.ADDR/BND.PORT
	var rest int
	switch head[3] {
	case 0x01:
		rest = 4 + 2
	case 0x04:
		rest = 16 + 2
	default:
		ln := make([]byte, 1)
		if _, err := ioReadFull(conn, ln); err != nil {
			return err
		}
		rest = int(ln[0]) + 2
	}
	if rest > 0 {
		buf := make([]byte, rest)
		if _, err := ioReadFull(conn, buf); err != nil {
			return err
		}
	}
	return nil
}

func socks4Connect(conn net.Conn, u *url.URL, host string, port int, remoteDNS bool) error {
	var ip net.IP
	var tail []byte
	userid := ""
	if u.User != nil {
		userid = u.User.Username()
	}
	if remoteDNS { // socks4a：发域名（0.0.0.x 约定）
		ip = net.IPv4(0, 0, 0, 1).To4()
		tail = []byte(host + "\x00")
	} else { // socks4：本地解析
		ips, err := net.DefaultResolver.LookupIPAddr(context.Background(), host)
		if err != nil || len(ips) == 0 {
			return fmt.Errorf("本地解析 %s 失败（可改用 socks4a/socks5h 让代理远端解析）", host)
		}
		ip = ips[0].IP.To4()
		if ip == nil {
			return fmt.Errorf("%s 无 IPv4 地址（socks4 仅支持 IPv4）", host)
		}
	}
	req := []byte{0x04, 0x01, byte(port >> 8), byte(port)}
	req = append(req, ip...)
	req = append(req, userid...)
	req = append(req, 0x00)
	req = append(req, tail...)
	if _, err := conn.Write(req); err != nil {
		return err
	}
	rsp := make([]byte, 8)
	if _, err := ioReadFull(conn, rsp); err != nil {
		return fmt.Errorf("代理无响应: %v", err)
	}
	if rsp[1] != 0x5A {
		return fmt.Errorf("代理连接失败（SOCKS4 code=0x%02x）", rsp[1])
	}
	return nil
}

func ioReadFull(conn net.Conn, buf []byte) (int, error) {
	total := 0
	for total < len(buf) {
		n, err := conn.Read(buf[total:])
		total += n
		if err != nil {
			return total, err
		}
	}
	return total, nil
}

// ---------- Relay 上的代理状态管理 ----------

// ProxyInfo 返回当前代理状态。
func (r *Relay) ProxyInfo() ProxyInfo {
	r.proxyMu.Lock()
	defer r.proxyMu.Unlock()
	return ProxyInfo{Enabled: r.proxyEnabled, URL: r.proxyURL}
}

// ConfigureProxy 配置并热更新代理（raw 为空且 enabled=false 表示关闭）。
// enabled=true 时持久化 URL 到 proxyFile；false 时持久化为空（重启后仍关闭）。
func (r *Relay) ConfigureProxy(raw string, enabled bool) error {
	var client *http.Client
	raw = strings.TrimSpace(raw)
	if enabled {
		var err error
		if client, err = buildProxyClient(raw); err != nil {
			return err
		}
	}

	r.proxyMu.Lock()
	r.proxyClient = client // nil = 禁用
	r.proxyEnabled = enabled
	if raw != "" {
		r.proxyURL = raw // 关闭时记住地址，便于 UI 回显
	}
	r.proxyMu.Unlock()

	if r.opts.ProxyFile != "" {
		persist := ""
		if enabled {
			persist = raw
		}
		dir := filepath.Dir(r.opts.ProxyFile)
		_ = os.MkdirAll(dir, 0o755)
		if err := os.WriteFile(r.opts.ProxyFile, []byte(persist), 0o600); err != nil {
			return fmt.Errorf("已启用，但写入 %s 失败（重启后不生效）: %v", filepath.Base(r.opts.ProxyFile), err)
		}
	}
	return nil
}

// TestProxyURL 经指定代理探测外网连通性，返回耗时毫秒。
func TestProxyURL(raw string) (int64, error) {
	client, err := buildProxyClient(raw)
	if err != nil {
		return 0, err
	}
	client.Timeout = 8 * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://www.gstatic.com/generate_204", nil)
	if err != nil {
		return 0, err
	}
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	ms := time.Since(start).Milliseconds()
	if resp.StatusCode >= 400 {
		return ms, fmt.Errorf("代理可达但测试地址返回 HTTP %d", resp.StatusCode)
	}
	return ms, nil
}

// currentProxyClient 取当前生效的代理客户端（nil = 未启用）。
func (r *Relay) currentProxyClient() *http.Client {
	r.proxyMu.Lock()
	defer r.proxyMu.Unlock()
	return r.proxyClient
}

// loadPersistedProxy 启动时读取持久化代理（file 内容优先级低于显式 flag）。
func (r *Relay) loadPersistedProxy() {
	if r.opts.ProxyFile == "" {
		return
	}
	data, err := os.ReadFile(r.opts.ProxyFile)
	if err != nil {
		return
	}
	raw := strings.TrimSpace(string(data))
	if raw == "" {
		return
	}
	if client, err := buildProxyClient(raw); err == nil {
		r.proxyMu.Lock()
		r.proxyClient = client
		r.proxyEnabled = true
		r.proxyURL = raw
		r.proxyMu.Unlock()
		log.Printf("relay: 已启用科学加速代理 %s", raw)
	} else {
		log.Printf("relay: proxy.conf 中的代理无效，已忽略: %v", err)
	}
}
