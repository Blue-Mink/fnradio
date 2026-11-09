// Package takeover 实现飞牛音乐 unix socket 的接管/恢复（身份感知 fail-closed）。
//
// 核心：任何 mv/unlink 之前，先用 SO_PEERCRED + /proc/<pid>/exe/cmdline 识别
// socket 归属，只在确认安全时才动作；发现外来接管（如 fnmusic-ext）一律 fail-closed。
package takeover

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// Unsafe 表示拓扑不安全，拒绝动作。
type Unsafe struct{ msg string }

func (e *Unsafe) Error() string { return e.msg }

func unsafe(format string, a ...any) error { return &Unsafe{fmt.Sprintf(format, a...)} }

// 路径常量。
const (
	Target        = "/var/run/trim_music.socket"
	Upstream      = "/var/run/trim_music_upstream.socket"
	ChainUpstream = "/var/run/fnradio_upstream.socket"
)

// RADIOMarker 中继进程识别标记（cmdline/exe 里的二进制名）。
var RADIOMarker = "fnradio"

const musicExtMarker = "fnmusic-ext"

// Kind 表示 socket 归属。
type Kind string

const (
	KindAbsent     Kind = "absent"
	KindStale      Kind = "stale"
	KindOfficial   Kind = "official"
	KindFnradio    Kind = "fnradio"
	KindFnmusicExt Kind = "fnmusic-ext"
	KindForeign    Kind = "foreign"
	KindUnknown    Kind = "unknown"
)

// Snapshot 一次 socket 识别结果。
type Snapshot struct {
	Kind    Kind   `json:"kind"`
	Inode   *inode `json:"-"`
	PID     int    `json:"pid"`
	Exe     string `json:"exe"`
	Cmdline string `json:"cmdline"`
}

type inode struct {
	dev, ino uint64
}

func (s Snapshot) same(other Snapshot) bool {
	return s.Inode != nil && other.Inode != nil && *s.Inode == *other.Inode
}

func lstatInode(path string) (*inode, error) {
	var st syscall.Stat_t
	if err := syscall.Lstat(path, &st); err != nil {
		return nil, err
	}
	return &inode{uint64(st.Dev), st.Ino}, nil
}

func isSocket(path string) bool {
	st, err := os.Lstat(path)
	if err != nil {
		return false
	}
	return st.Mode()&os.ModeSocket != 0
}

// peer 连接 socket 后用 SO_PEERCRED 拿监听者 pid。
func peer(path string, timeout time.Duration) (int, error) {
	conn, err := net.DialTimeout("unix", path, timeout)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	uc, ok := conn.(*net.UnixConn)
	if !ok {
		return 0, errors.New("not unix conn")
	}
	raw, err := uc.SyscallConn()
	if err != nil {
		return 0, err
	}
	var ucred *unix.Ucred
	raw.Control(func(fd uintptr) {
		ucred, _ = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
	})
	if ucred == nil {
		return 0, errors.New("no ucred")
	}
	return int(ucred.Pid), nil
}

func procInfo(pid int) (exe, cmdline string) {
	if p, err := os.Readlink(fmt.Sprintf("/proc/%d/exe", pid)); err == nil {
		exe = p
	}
	if b, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid)); err == nil {
		cmdline = strings.ReplaceAll(string(b), "\x00", " ")
	}
	return
}

// probeService 连接 socket 发 GET /_ext/livez，返回 service 字段（识别 fnmusic-ext）。
func probeService(path string, timeout time.Duration) string {
	conn, err := net.DialTimeout("unix", path, timeout)
	if err != nil {
		return ""
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(timeout))
	_, _ = conn.Write([]byte("GET /_ext/livez HTTP/1.1\r\nHost: unix\r\nConnection: close\r\n\r\n"))
	var buf []byte
	tmp := make([]byte, 4096)
	for {
		n, err := conn.Read(tmp)
		if n > 0 {
			buf = append(buf, tmp[:n]...)
		}
		if err != nil {
			break
		}
	}
	if i := strings.Index(string(buf), "\r\n\r\n"); i >= 0 {
		body := buf[i+4:]
		var v struct {
			Service string `json:"service"`
		}
		if json.Unmarshal(body, &v) == nil {
			return v.Service
		}
	}
	return ""
}

// SnapshotOf 识别 socket 归属。
func SnapshotOf(path string) Snapshot {
	ino, err := lstatInode(path)
	if err != nil {
		return Snapshot{Kind: KindAbsent}
	}
	if !isSocket(path) {
		return Snapshot{Kind: KindUnknown, Inode: ino}
	}
	pid, err := peer(path, 500*time.Millisecond)
	if err != nil {
		// 连接被拒（无监听）且 inode 未变 → 残留空文件
		if cur, e := lstatInode(path); e == nil && *cur == *ino {
			return Snapshot{Kind: KindStale, Inode: ino}
		}
		return Snapshot{Kind: KindUnknown, Inode: ino}
	}
	exe, cmdline := procInfo(pid)
	name := baseName(exe)
	kind := KindForeign
	switch {
	case name == "trim-music" || strings.Contains(cmdline, "trim-music"):
		kind = KindOfficial
	case strings.Contains(cmdline, RADIOMarker) || name == RADIOMarker:
		kind = KindFnradio
	case probeService(path, time.Second) == musicExtMarker:
		kind = KindFnmusicExt
	}
	return Snapshot{Kind: kind, Inode: ino, PID: pid, Exe: exe, Cmdline: cmdline}
}

func baseName(p string) string {
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		return p[i+1:]
	}
	return p
}

// renameat2 noreplace。
func renameat2Noreplace(src, dst string) error {
	err := unix.Renameat2(unix.AT_FDCWD, src, unix.AT_FDCWD, dst, unix.RENAME_NOREPLACE)
	if err != nil {
		return unsafe("renameat2 noreplace refused: %v", err)
	}
	return nil
}

func unlinkStale(path string, snap Snapshot) error {
	if snap.Kind != KindStale {
		return unsafe("%s is not stale; refuse unlink", path)
	}
	if cur, _ := lstatInode(path); cur == nil || *cur != *snap.Inode {
		return unsafe("%s changed before unlink", path)
	}
	if SnapshotOf(path).Kind != KindStale {
		return unsafe("%s changed before unlink", path)
	}
	return os.Remove(path)
}

// Takeover 接管官方 socket。返回结果描述。
func Takeover(target, upstream, chain string) (string, error) {
	t := SnapshotOf(target)
	u := SnapshotOf(upstream)

	if t.Kind == KindFnradio {
		if SnapshotOf(chain).Kind == KindFnmusicExt {
			return "chained", nil
		}
		return "already", nil
	}

	if t.Kind == KindFnmusicExt {
		c := SnapshotOf(chain)
		if c.Kind == KindStale {
			if err := unlinkStale(chain, c); err != nil {
				return "", err
			}
			c = SnapshotOf(chain)
		}
		if c.Kind != KindAbsent {
			return "", unsafe("chain upstream occupied (kind=%s pid=%d); refuse chain takeover", c.Kind, c.PID)
		}
		if err := renameat2Noreplace(target, chain); err != nil {
			return "", err
		}
		return "chained", nil
	}

	if t.Kind == KindForeign {
		return "", unsafe("target owned by foreign process (pid=%d exe=%s); refuse takeover", t.PID, t.Exe)
	}

	if t.Kind == KindStale {
		if err := unlinkStale(target, t); err != nil {
			return "", err
		}
		t = SnapshotOf(target)
	}

	if u.Kind == KindStale {
		if err := unlinkStale(upstream, u); err != nil {
			return "", err
		}
		u = SnapshotOf(upstream)
	}

	if u.Kind == KindForeign || u.Kind == KindFnradio {
		return "", unsafe("upstream not official (kind=%s); refuse takeover", u.Kind)
	}

	if t.Kind == KindOfficial {
		if u.Kind == KindOfficial {
			// 官方同时占 target 和 upstream = 孤儿 → 回收 upstream 孤儿
			if SnapshotOf(target).same(t) && !SnapshotOf(upstream).same(u) {
				return "", unsafe("upstream changed before reclaim")
			}
			if err := os.Remove(upstream); err != nil {
				return "", err
			}
		}
		if err := renameat2Noreplace(target, upstream); err != nil {
			return "", err
		}
		return "taken", nil
	}

	if t.Kind == KindAbsent {
		if SnapshotOf(chain).Kind == KindFnmusicExt {
			return "chained", nil
		}
		if u.Kind == KindOfficial {
			return "bind", nil
		}
		return "absent", nil
	}

	return "", unsafe("ambiguous socket topology (target=%s upstream=%s); refuse takeover", t.Kind, u.Kind)
}

// Restore 恢复官方 socket。返回结果描述。
func Restore(target, upstream, chain string) (string, error) {
	t := SnapshotOf(target)
	u := SnapshotOf(upstream)
	c := SnapshotOf(chain)

	if t.Kind == KindForeign || t.Kind == KindFnradio || t.Kind == KindFnmusicExt {
		return "", unsafe("target occupied by live listener (kind=%s); refuse restore", t.Kind)
	}

	if t.Kind == KindStale {
		if err := unlinkStale(target, t); err != nil {
			return "", err
		}
		t = SnapshotOf(target)
	}

	if c.Kind == KindFnmusicExt {
		if t.Kind != KindAbsent {
			return "", unsafe("target not vacant for chain restore (kind=%s)", t.Kind)
		}
		if err := renameat2Noreplace(chain, target); err != nil {
			return "", err
		}
		return "chain_restored", nil
	}

	if c.Kind == KindStale {
		_ = unlinkStale(chain, c)
	}

	if u.Kind == KindAbsent {
		return "no_upstream", nil
	}
	if u.Kind == KindStale {
		if err := unlinkStale(upstream, u); err != nil {
			return "", err
		}
		return "reclaimed_stale_upstream", nil
	}
	if u.Kind == KindForeign || u.Kind == KindFnradio || u.Kind == KindFnmusicExt {
		return "", unsafe("upstream not official (kind=%s); refuse restore", u.Kind)
	}

	if t.Kind == KindOfficial {
		_ = os.Remove(upstream)
		return "official_already_at_target", nil
	}
	if t.Kind != KindAbsent {
		return "", unsafe("ambiguous topology (target=%s); refuse restore", t.Kind)
	}

	if err := renameat2Noreplace(upstream, target); err != nil {
		return "", err
	}
	return "restored", nil
}
