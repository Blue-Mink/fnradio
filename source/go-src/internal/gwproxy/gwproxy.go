// Package gwproxy 实现飞牛统一网关 sidecar（unix socket 前缀剥离 + HTML 改写）。
package gwproxy

import (
	"bytes"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"regexp"
	"strings"
)

// Proxy 统一网关 sidecar。
type Proxy struct {
	prefix  string
	target  *url.URL
	reverse *httputil.ReverseProxy
}

// New 构造网关 sidecar（转发到 targetWeb）。
func New(prefix, targetWeb string) *Proxy {
	target, _ := url.Parse("http://" + targetWeb)
	p := &Proxy{prefix: strings.TrimRight(prefix, "/"), target: target}
	rp := httputil.NewSingleHostReverseProxy(target)
	// 网关 sidecar 转发的是本地回环 web 服务（:32610），必须直连、绝不走系统代理
	//（dog-dev 系统代理会设 HTTP_PROXY=127.0.0.1:37710，目标 ":32610" 空 host 会被代理劫持）。
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = nil
	rp.Transport = tr
	origDirector := rp.Director
	rp.Director = func(req *http.Request) {
		origDirector(req)
		req.URL.Scheme = target.Scheme
		req.URL.Host = target.Host
	}
	rp.ModifyResponse = func(resp *http.Response) error {
		ct := resp.Header.Get("Content-Type")
		if strings.Contains(ct, "text/html") {
			body, _ := readBody(resp)
			resp.Body = io.NopCloser(bytes.NewReader(rewriteHTML(body, p.prefix)))
			resp.ContentLength = -1
			resp.Header.Del("Content-Length")
		}
		return nil
	}
	rp.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		http.Error(w, "bad gateway", http.StatusBadGateway)
	}
	p.reverse = rp
	return p
}

// Handler 处理一个带前缀的请求（前缀剥离 + 转发）。
func (p *Proxy) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if path == p.prefix {
			http.Redirect(w, r, p.prefix+"/", http.StatusMovedPermanently)
			return
		}
		if !strings.HasPrefix(path, p.prefix+"/") {
			http.NotFound(w, r)
			return
		}
		r.URL.Path = strings.TrimPrefix(path, p.prefix)
		if r.URL.Path == "" {
			r.URL.Path = "/"
		}
		// 同步 RawPath：imgproxy 参数里 %2F（https:// 的双斜杠）编码在 RawPath 里，
		// 只剥 Path 会让 RawPath 与 Path 失配，ReverseProxy 退回重新编码 Path，
		// %2F 变字面 /，后端 ServeMux cleanPath 折叠双斜杠并 307 → 封面图标加载失败。
		if raw := r.URL.RawPath; raw != "" {
			if trimmed := strings.TrimPrefix(raw, p.prefix); trimmed != raw && trimmed != "" {
				r.URL.RawPath = trimmed
			} else {
				r.URL.RawPath = ""
			}
		}
		p.reverse.ServeHTTP(w, r)
	})
}

// Run 监听 unix socket 并服务（阻塞）。
func (p *Proxy) Run(sock string) error {
	_ = removeSocket(sock)
	ln, err := net.Listen("unix", sock)
	if err != nil {
		return err
	}
	_ = chmodSocket(sock)
	log.Printf("gateway: listening %s (prefix=%s → %s)", sock, p.prefix, p.target)
	return http.Serve(ln, p.Handler())
}

// htmlAbs 匹配 href/src/content="... 开头的绝对路径。
var htmlAbs = regexp.MustCompile(`((?:href|src|content)=")(/)`)

func rewriteHTML(body []byte, prefix string) []byte {
	return htmlAbs.ReplaceAll(body, []byte("${1}"+prefix+"/"))
}

func readBody(resp *http.Response) ([]byte, int64) {
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(resp.Body)
	resp.Body.Close()
	return buf.Bytes(), int64(buf.Len())
}

func removeSocket(path string) error {
	if st, err := os.Lstat(path); err == nil && st.Mode()&os.ModeSocket != 0 {
		return os.Remove(path)
	}
	return nil
}

func chmodSocket(path string) error { return os.Chmod(path, 0o666) }
