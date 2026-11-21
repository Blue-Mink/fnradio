// Package configsrc 实现「在线配置清单」读取：从仓库裸文件地址拉取
// sources.json（电台数据源）/version.json（版本与更新日志），带本地缓存与
// 失败回退（远端不可用 → 用缓存 → 再不行用内置默认）。
//
// 设计目标：用户在仓库里加数据源/发新版时，app 无需二次打包即可读到。
// 只读、匿名访问，清单里不放任何凭据。
package configsrc

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Sources 电台数据源清单（对应 sources.json）。
type Sources struct {
	Radio []string `json:"sources"`
	CN    []string `json:"cn_sources"`
}

// VersionDoc 版本信息（对应 version.json），供「应用内更新 / 使用说明」读取。
type VersionDoc struct {
	Version   string `json:"version"`
	Changelog string `json:"changelog"`
	Notes     string `json:"notes"`
}

// Source 标记本次数据来自哪里，便于 UI 显示「在线/缓存/内置」。
type Source string

const (
	FromRemote  Source = "remote"
	FromCache   Source = "cache"
	FromDefault Source = "default"
)

// Client 在线清单客户端。
type Client struct {
	RawBase  string        // 裸文件根地址，末尾含 '/'，如 .../raw/branch/main/
	CacheDir string        // 缓存目录（可空=不落盘）
	TTL      time.Duration // 缓存有效期；<=0 视为永不过期
	HTTP     *http.Client  // 可空=用默认客户端
	Fallback Sources       // 内置默认清单（远端与缓存都不可用时使用）
}

type cacheEnvelope struct {
	FetchedAt time.Time       `json:"fetched_at"`
	Payload   json.RawMessage `json:"payload"`
}

func (c *Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 8 * time.Second}
}

func (c *Client) url(name string) string {
	return strings.TrimRight(c.RawBase, "/") + "/" + name
}

func validSources(s Sources) bool {
	if len(s.Radio) == 0 {
		return false
	}
	all := append(append([]string{}, s.Radio...), s.CN...)
	for _, v := range all {
		if strings.TrimSpace(v) == "" {
			return false
		}
	}
	return true
}

// fetch 拉取单个 JSON 文件原始字节。
func (c *Client) fetch(ctx context.Context, name string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url(name), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "fnradio-config/1.0")
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("http %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 1<<20))
}

func (c *Client) cachePath(name string) string {
	if c.CacheDir == "" {
		return ""
	}
	return filepath.Join(c.CacheDir, "fnradio-"+strings.TrimSuffix(name, ".json")+".cache.json")
}

func (c *Client) readCache(name string) (json.RawMessage, time.Time, bool) {
	p := c.cachePath(name)
	if p == "" {
		return nil, time.Time{}, false
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, time.Time{}, false
	}
	var env cacheEnvelope
	if json.Unmarshal(b, &env) != nil || len(env.Payload) == 0 {
		return nil, time.Time{}, false
	}
	return env.Payload, env.FetchedAt, true
}

func (c *Client) writeCache(name string, payload []byte) {
	p := c.cachePath(name)
	if p == "" {
		return
	}
	_ = os.MkdirAll(c.CacheDir, 0o755)
	env := cacheEnvelope{FetchedAt: time.Now(), Payload: payload}
	if b, err := json.Marshal(env); err == nil {
		_ = os.WriteFile(p, b, 0o644)
	}
}

func cacheFresh(t time.Time, ttl time.Duration) bool {
	if ttl <= 0 {
		return true
	}
	return time.Since(t) < ttl
}

// LoadSources 返回数据源清单及其来源。
// 顺序：有效缓存未过期 → 直接用；否则拉远端校验后缓存；失败则用缓存（哪怕过期）；再失败用内置默认。
func (c *Client) LoadSources(ctx context.Context) (Sources, Source) {
	var out Sources
	name := "sources.json"
	if payload, at, ok := c.readCache(name); ok && cacheFresh(at, c.TTL) {
		if json.Unmarshal(payload, &out) == nil && validSources(out) {
			return out, FromCache
		}
	}
	if payload, err := c.fetch(ctx, name); err == nil {
		var got Sources
		if json.Unmarshal(payload, &got) == nil && validSources(got) {
			c.writeCache(name, payload)
			return got, FromRemote
		}
	}
	if payload, _, ok := c.readCache(name); ok {
		if json.Unmarshal(payload, &out) == nil && validSources(out) {
			return out, FromCache
		}
	}
	return c.Fallback, FromDefault
}

// LoadVersion 返回版本信息及其来源（失败回退逻辑同上，但默认值为空版本）。
func (c *Client) LoadVersion(ctx context.Context) (VersionDoc, Source) {
	var out VersionDoc
	name := "version.json"
	if payload, at, ok := c.readCache(name); ok && cacheFresh(at, c.TTL) {
		if json.Unmarshal(payload, &out) == nil && out.Version != "" {
			return out, FromCache
		}
	}
	if payload, err := c.fetch(ctx, name); err == nil {
		var got VersionDoc
		if json.Unmarshal(payload, &got) == nil && got.Version != "" {
			c.writeCache(name, payload)
			return got, FromRemote
		}
	}
	if payload, _, ok := c.readCache(name); ok {
		if json.Unmarshal(payload, &out) == nil && out.Version != "" {
			return out, FromCache
		}
	}
	return VersionDoc{Version: "0.0.0"}, FromDefault
}
