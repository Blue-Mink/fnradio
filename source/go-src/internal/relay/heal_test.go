package relay

import (
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/Blue-Mink/fnradio/internal/takeover"
)

// fakeOfficialScript 起一个伪装成官方 trim-music 的 unix socket listener：
// accept 后立刻 close，模拟官方服务在监听但不回真实内容。
const fakeOfficialScript = `
import socket, os, sys, time
p = sys.argv[1]
try:
    os.unlink(p)
except Exception:
    pass
s = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
s.bind(p)
s.listen(16)
while True:
    try:
        c, _ = s.accept()
        c.close()
    except Exception:
        time.sleep(0.05)
`

// startFakeOfficial 起一个 argv[0] 伪装为 trim-music 的进程，让 takeover.SnapshotOf
// 通过 cmdline 把它识别为 official。等 socket 就绪后返回进程句柄。
func startFakeOfficial(t *testing.T, sock string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command("python3", "-c", fakeOfficialScript, sock)
	cmd.Args[0] = "trim-music" // 伪装 argv[0] → cmdline 含 trim-music → KindOfficial
	if err := cmd.Start(); err != nil {
		t.Fatalf("start fake official: %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Lstat(sock); err == nil {
			return cmd
		}
		time.Sleep(50 * time.Millisecond)
	}
	_ = cmd.Process.Kill()
	t.Fatalf("fake official socket not ready")
	return nil
}

func stopFakeOfficial(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
}

// waitForKind 轮询直到 path 的归属变成 wantKind（超时则失败）。
func waitForKind(t *testing.T, path string, want takeover.Kind) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if takeover.SnapshotOf(path).Kind == want {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("path %s never became kind %s (last=%s)", path, want, takeover.SnapshotOf(path).Kind)
}

func newTestRelay(dir string) *Relay {
	return New(Options{
		RelaySocket:  filepath.Join(dir, "trim_music.socket"),
		UpstreamSock: filepath.Join(dir, "trim_music_upstream.socket"),
		ChainSock:    filepath.Join(dir, "fnradio_upstream.socket"),
	})
}

// TestShutdownKeepsForeignTarget 回归：relay 的 listener 被官方顶掉（变孤儿）后，
// Shutdown 绝不能把 target（此时是官方的 socket 文件）误删。
func TestShutdownKeepsForeignTarget(t *testing.T) {
	dir := t.TempDir()
	r := newTestRelay(dir)

	// 官方占 target；relay 从未成功 bind（ln 为 nil），等价于"被顶掉后 listener 已关"。
	official := startFakeOfficial(t, r.opts.RelaySocket)
	defer stopFakeOfficial(t, official)

	if takeover.SnapshotOf(r.opts.RelaySocket).Kind != takeover.KindOfficial {
		t.Fatalf("precondition: target should be official")
	}

	r.Shutdown()

	if _, err := os.Lstat(r.opts.RelaySocket); err != nil {
		t.Fatalf("Shutdown removed foreign target (regression): %v", err)
	}
}

// TestSelfHealRetakesOver 回归：官方抢回 target 后，healOnce 应重新接管并换绑。
func TestSelfHealRetakesOver(t *testing.T) {
	// 测试进程的 exe 名是 <pkg>.test；把 RADIOMarker 指向它，让 relay 自己的 listener
	// 能被 SnapshotOf 识别为 fnradio（真实环境是 fnradio 二进制，天然命中）。
	origMarker := takeover.RADIOMarker
	takeover.RADIOMarker = filepath.Base(os.Args[0])
	defer func() { takeover.RADIOMarker = origMarker }()

	dir := t.TempDir()
	r := newTestRelay(dir)

	// 1. 官方先 bind target
	official1 := startFakeOfficial(t, r.opts.RelaySocket)

	// 2. relay 接管：官方应被 rename 到 upstream，relay 占 target
	r.takeoverAndBind()
	if got := takeover.SnapshotOf(r.opts.RelaySocket).Kind; got != takeover.KindFnradio {
		t.Fatalf("after takeover, target kind = %s, want fnradio", got)
	}
	if got := takeover.SnapshotOf(r.opts.UpstreamSock).Kind; got != takeover.KindOfficial {
		t.Fatalf("after takeover, upstream kind = %s, want official", got)
	}

	// 3. 官方抢回：停旧官方，起新的重新 bind target（unlink relay 文件，relay 变孤儿）
	stopFakeOfficial(t, official1)
	official2 := startFakeOfficial(t, r.opts.RelaySocket)
	defer stopFakeOfficial(t, official2)
	waitForKind(t, r.opts.RelaySocket, takeover.KindOfficial)

	// 4. 自愈
	r.healOnce()

	// 5. 验证：target 重新是 relay，upstream 重新是官方
	if got := takeover.SnapshotOf(r.opts.RelaySocket).Kind; got != takeover.KindFnradio {
		t.Fatalf("after heal, target kind = %s, want fnradio", got)
	}
	if got := takeover.SnapshotOf(r.opts.UpstreamSock).Kind; got != takeover.KindOfficial {
		t.Fatalf("after heal, upstream kind = %s, want official", got)
	}

	// 清理
	r.Shutdown()
}

// TestIsClosedErr 单元：识别 listener 被关闭的错误。
func TestIsClosedErr(t *testing.T) {
	if !isClosedErr(nil) {
		t.Fatal("nil should be closed")
	}
	if !isClosedErr(errors.New("accept unix /x: use of closed network connection")) {
		t.Fatal("closed network connection should be recognized")
	}
	if isClosedErr(errors.New("unexpected error")) {
		t.Fatal("unexpected error should not be closed")
	}
	// 用真实关闭的 listener 触发一次真实错误
	ln, err := net.Listen("unix", filepath.Join(t.TempDir(), "x.sock"))
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	_ = ln.Close()
	_, err = ln.Accept()
	if !isClosedErr(err) {
		t.Fatalf("real closed listener accept err = %v, want closed", err)
	}
}
