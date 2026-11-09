package relay

// 科学加速代理测试：协议校验 + 真实 SOCKS5 握手 + 配置/持久化。

import (
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBuildProxyClientValidation(t *testing.T) {
	cases := []struct {
		raw    string
		wantOK bool
	}{
		{"", false},
		{"not-a-url", false},
		{"ftp://1.2.3.4:21", false},
		{"http://", false},
		{"http://127.0.0.1:7890", true},
		{"https://proxy.example.com:3128", true},
		{"socks5://127.0.0.1:1080", true},
		{"socks5h://user:pass@127.0.0.1:1080", true},
		{"socks4://127.0.0.1:1080", true},
		{"socks4a://127.0.0.1:1080", true},
	}
	for _, c := range cases {
		_, err := buildProxyClient(c.raw)
		if c.wantOK && err != nil {
			t.Errorf("buildProxyClient(%q) 意外失败: %v", c.raw, err)
		}
		if !c.wantOK && err == nil {
			t.Errorf("buildProxyClient(%q) 应失败", c.raw)
		}
	}
}

// fakeSocks5 极简 SOCKS5 服务器：免认证，CONNECT 成功后把请求转发给 dst。
func fakeSocks5(t *testing.T, dst string) *httptest.Server {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ts := &httptest.Server{
		Listener: ln,
		Config: &http.Server{
			Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}),
		},
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go serveSocks5(c, dst)
		}
	}()
	t.Cleanup(func() { _ = ln.Close() })
	return ts
}

func serveSocks5(c net.Conn, dst string) {
	defer c.Close()
	hello := make([]byte, 64)
	n, _ := io.ReadAtLeast(c, hello, 2)
	if n < 2 || hello[0] != 0x05 {
		return
	}
	_, _ = c.Write([]byte{0x05, 0x00}) // 免认证
	head := make([]byte, 4)
	if _, err := io.ReadFull(c, head); err != nil {
		return
	}
	var addrLen int
	switch head[3] {
	case 0x01:
		addrLen = 4
	case 0x04:
		addrLen = 16
	case 0x03:
		b := make([]byte, 1)
		if _, err := io.ReadFull(c, b); err != nil {
			return
		}
		addrLen = int(b[0])
	default:
		return
	}
	addr := make([]byte, addrLen+2) // addr + port
	if _, err := io.ReadFull(c, addr); err != nil {
		return
	}
	_, _ = c.Write([]byte{0x05, 0x00, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
	host := ""
	if head[3] == 0x01 {
		host = net.IP(addr[:4]).String()
	} else if head[3] == 0x03 {
		host = string(addr[:addrLen])
	} else {
		host = net.IP(addr[:16]).String()
	}
	port := binary.BigEndian.Uint16(addr[addrLen : addrLen+2])
	up, err := net.Dial("tcp", net.JoinHostPort(host, itoa(int(port))))
	if err != nil {
		return
	}
	defer up.Close()
	go func() { _, _ = io.Copy(up, c) }()
	_, _ = io.Copy(c, up)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [8]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func TestSocks5ViaRelay(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("VIASOCKS5"))
	}))
	defer up.Close()
	target := up.Listener.Addr().String() // host:port
	socks := fakeSocks5(t, target)

	client, err := buildProxyClient("socks5h://" + socks.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	client.Timeout = 5 * time.Second
	resp, err := client.Get("http://" + target + "/x")
	if err != nil {
		t.Fatalf("经 socks5 请求失败: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if string(body) != "VIASOCKS5" {
		t.Fatalf("body=%q (want VIASOCKS5)", body)
	}
}

func TestConfigureProxyPersistAndDisable(t *testing.T) {
	dir := t.TempDir()
	pf := filepath.Join(dir, "proxy.conf")
	r := New(Options{ProxyFile: pf})

	// 启用
	if err := r.ConfigureProxy("socks5://127.0.0.1:1080", true); err != nil {
		t.Fatalf("enable: %v", err)
	}
	info := r.ProxyInfo()
	if !info.Enabled || info.URL != "socks5://127.0.0.1:1080" {
		t.Fatalf("info=%+v", info)
	}
	if data, _ := os.ReadFile(pf); string(data) != "socks5://127.0.0.1:1080" {
		t.Fatalf("persisted=%q", data)
	}
	if r.currentProxyClient() == nil {
		t.Fatal("client should be set")
	}

	// 关闭：client 清空、文件清空、URL 记忆保留
	if err := r.ConfigureProxy("", false); err != nil {
		t.Fatalf("disable: %v", err)
	}
	info = r.ProxyInfo()
	if info.Enabled || r.currentProxyClient() != nil || info.URL != "socks5://127.0.0.1:1080" {
		t.Fatalf("after disable info=%+v", info)
	}
	if data, _ := os.ReadFile(pf); len(data) != 0 {
		t.Fatalf("disabled file should be empty, got %q", data)
	}

	// 非法地址拒绝且不落盘
	if err := r.ConfigureProxy("ftp://x:1", true); err == nil {
		t.Fatal("invalid scheme should fail")
	}
	if info := r.ProxyInfo(); info.Enabled {
		t.Fatal("failed configure must not enable")
	}
}

func TestLoadPersistedProxy(t *testing.T) {
	dir := t.TempDir()
	pf := filepath.Join(dir, "proxy.conf")
	_ = os.WriteFile(pf, []byte("http://127.0.0.1:7890\n"), 0o600)
	r := New(Options{ProxyFile: pf})
	info := r.ProxyInfo()
	if !info.Enabled || info.URL != "http://127.0.0.1:7890" {
		t.Fatalf("info=%+v", info)
	}
	// 空文件 = 禁用
	_ = os.WriteFile(pf, []byte(""), 0o600)
	r2 := New(Options{ProxyFile: pf})
	if r2.ProxyInfo().Enabled {
		t.Fatal("empty file should stay disabled")
	}
}

func TestTestProxyURLInvalid(t *testing.T) {
	if _, err := TestProxyURL("ftp://127.0.0.1:21"); err == nil {
		t.Fatal("invalid scheme should fail")
	}
}
