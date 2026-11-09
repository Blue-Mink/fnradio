package relay

import (
	"encoding/json"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/Blue-Mink/fnradio/internal/core"
	"github.com/Blue-Mink/fnradio/internal/takeover"
)

// connEvent 一次连通性探测。
type connEvent struct {
	ok bool
	ts time.Time
}

const (
	connOKTTL    = 30 * time.Minute
	connFailTTL  = 15 * time.Minute
	connHistTTL  = 30 * time.Minute
	connHistMax  = 8
	prewarmConcu = 30
)

// connTrack 连通性跟踪（正/负缓存 + 抖动历史）。
type connTrack struct {
	mu      sync.Mutex
	ok      map[string]time.Time
	fail    map[string]time.Time
	history map[string][]connEvent
	warmed  bool
}

func (c *connTrack) init() {
	if c.ok == nil {
		c.ok = map[string]time.Time{}
		c.fail = map[string]time.Time{}
		c.history = map[string][]connEvent{}
	}
}

func (c *connTrack) record(host string, ok bool) {
	if host == "" {
		return
	}
	c.init()
	now := time.Now()
	c.mu.Lock()
	defer c.mu.Unlock()
	if ok {
		c.ok[host] = now
		delete(c.fail, host)
	} else {
		c.fail[host] = now
		delete(c.ok, host)
	}
	hist := c.history[host]
	hist = append(hist, connEvent{ok, now})
	cutoff := now.Add(-connHistTTL)
	kept := hist[:0]
	for _, e := range hist {
		if e.ts.After(cutoff) {
			kept = append(kept, e)
		}
	}
	if len(kept) > connHistMax {
		kept = kept[len(kept)-connHistMax:]
	}
	c.history[host] = kept
}

func (c *connTrack) isFail(host string) bool {
	c.init()
	c.mu.Lock()
	defer c.mu.Unlock()
	ts, ok := c.fail[host]
	if !ok {
		return false
	}
	if time.Since(ts) >= connFailTTL {
		delete(c.fail, host)
		return false
	}
	return true
}

func (c *connTrack) isUnstable(host string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	hist := c.history[host]
	if len(hist) < 3 {
		return false
	}
	hasOK, hasFail := false, false
	for _, e := range hist {
		if e.ok {
			hasOK = true
		} else {
			hasFail = true
		}
	}
	return hasOK && hasFail
}

// prewarm 并发预检热门电台流连通性。
func (c *connTrack) prewarm(stations []map[string]any) {
	c.init()
	now := time.Now()
	hosts := map[string]string{}
	for _, st := range stations {
		u := core.StationStreamURL(st)
		host := core.StreamHost(u)
		if host == "" {
			continue
		}
		c.mu.Lock()
		_, okHit := c.ok[host]
		_, failHit := c.fail[host]
		c.mu.Unlock()
		if now.Sub(c.ok[host]) < connOKTTL && okHit {
			continue
		}
		if now.Sub(c.fail[host]) < connFailTTL && failHit {
			continue
		}
		hosts[host] = u
	}
	if len(hosts) == 0 {
		c.mu.Lock()
		c.warmed = true
		c.mu.Unlock()
		return
	}
	sem := make(chan struct{}, prewarmConcu)
	var wg sync.WaitGroup
	for host, u := range hosts {
		wg.Add(1)
		go func(host, u string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			c.record(host, core.HostReachable(u, 4*time.Second))
		}(host, u)
	}
	wg.Wait()
	c.mu.Lock()
	c.warmed = true
	c.mu.Unlock()
}

// stats 四级连通性统计。
func (r *Relay) connStats() map[string]any {
	r.hotMu.Lock()
	stations := r.hotList
	r.hotMu.Unlock()
	total := len(stations)
	okN, failN, unstableN := 0, 0, 0
	seen := map[string]bool{}
	for _, st := range stations {
		host := core.StreamHost(core.StationStreamURL(st))
		if host == "" || seen[host] {
			continue
		}
		seen[host] = true
		switch {
		case r.conn.isFail(host) && r.conn.isUnstable(host):
			unstableN++
		case r.conn.isOK(host):
			okN++
		case r.conn.isFail(host):
			failN++
		}
	}
	pending := total - okN - failN - unstableN
	if pending < 0 {
		pending = 0
	}
	r.conn.mu.Lock()
	warmed := r.conn.warmed
	r.conn.mu.Unlock()
	return map[string]any{
		"total": total, "reachable": okN, "unreachable": failN, "unstable": unstableN,
		"pending": pending, "warmed": warmed,
	}
}

func (c *connTrack) isOK(host string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	ts, ok := c.ok[host]
	if !ok {
		return false
	}
	if time.Since(ts) >= connOKTTL {
		delete(c.ok, host)
		return false
	}
	return true
}

// connStatusOf 单 host 当前状态（ok / unstable / fail / pending）。
// 与 connStats 同口径：fail+unstable 归 unstable，优先 ok。
func (r *Relay) connStatusOf(host string) string {
	switch {
	case r.conn.isFail(host) && r.conn.isUnstable(host):
		return "unstable"
	case r.conn.isOK(host):
		return "ok"
	case r.conn.isFail(host):
		return "fail"
	}
	return "pending"
}

// probeLimit 单次 /gr-conn 请求内即时探测的未知 host 上限。
const probeLimit = 48

// ConnStatuses 批量查询流 URL 的 host 连通状态（供列表圆点）。
// 未知 host 用调用方给的 URL 即时探测（并发 12、单次 3s、上限 probeLimit），
// 结果记入 connTrack 缓存供后续复用。返回 map[host]status。
func (r *Relay) ConnStatuses(streamURLs []string) map[string]string {
	hostURL := map[string]string{} // host -> 代表性流 URL
	var hosts []string
	for _, u := range streamURLs {
		h := core.StreamHost(strings.TrimSpace(u))
		if h == "" {
			continue
		}
		if _, ok := hostURL[h]; !ok {
			hosts = append(hosts, h)
		}
		if _, ok := hostURL[h]; !ok || hostURL[h] == "" {
			hostURL[h] = strings.TrimSpace(u)
		}
	}
	// 即时探测未知 host
	var probe []string
	for _, h := range hosts {
		if !r.connStatusKnown(h) && len(probe) < probeLimit {
			probe = append(probe, h)
		}
	}
	if len(probe) > 0 {
		sem := make(chan struct{}, 12)
		var wg sync.WaitGroup
		for _, h := range probe {
			wg.Add(1)
			go func(h string) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				u := hostURL[h]
				if u == "" {
					u = "http://" + h + "/"
				}
				r.conn.record(h, core.HostReachable(u, 3*time.Second))
			}(h)
		}
		wg.Wait()
	}
	out := make(map[string]string, len(hosts))
	for _, h := range hosts {
		out[h] = r.connStatusOf(h)
	}
	return out
}

// connStatusKnown host 是否已有任一缓存结论（ok/fail/历史）。
func (r *Relay) connStatusKnown(host string) bool {
	r.conn.mu.Lock()
	defer r.conn.mu.Unlock()
	if _, ok := r.conn.ok[host]; ok {
		return true
	}
	if _, ok := r.conn.fail[host]; ok {
		return true
	}
	return len(r.conn.history[host]) > 0
}

// relayTopology 中继接管拓扑。
func (r *Relay) relayTopology() map[string]any {
	t := takeover.SnapshotOf(r.opts.RelaySocket).Kind
	u := takeover.SnapshotOf(r.opts.UpstreamSock).Kind
	c := takeover.SnapshotOf(r.opts.ChainSock).Kind
	mode := "standalone"
	if string(t) == "fnradio" && string(c) == "fnmusic-ext" {
		mode = "chained"
	} else if string(t) == "fnradio" {
		mode = "taken"
	}
	return map[string]any{
		"target": string(t), "upstream": string(u), "chain": string(c),
		"mode": mode, "enabled": r.isEnabled(),
	}
}

// StatusSnapshot 状态快照（连通性 + 拓扑）。
func (r *Relay) StatusSnapshot() map[string]any {
	snap := r.connStats()
	snap["service"] = "fnradio"
	snap["status"] = "ok"
	snap["relay"] = r.relayTopology()
	return snap
}

// statusLoop 每 30s 落盘状态。
func (r *Relay) statusLoop() {
	for {
		r.writeStatus()
		time.Sleep(30 * time.Second)
	}
}

// writeStatus 原子落盘状态 JSON。
func (r *Relay) writeStatus() {
	if r.statusPath == "" {
		return
	}
	data, _ := json.Marshal(r.StatusSnapshot())
	_ = os.WriteFile(r.statusPath, data, 0o644)
}
