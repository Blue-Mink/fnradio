package core

import "testing"

// TestStationToTrackHasTimestamps 保证 track VO 带 createdAt/updatedAt（秒级），
// 否则飞牛音乐前端 xx() 里 new Date(undefined*1e3).toISOString() 抛 RangeError，
// 导致整页电台列表渲染为空。
func TestStationToTrackHasTimestamps(t *testing.T) {
	st := map[string]any{
		"stationuuid": "abc-123",
		"name":        "Test Radio",
		"codec":       "MP3",
		"bitrate":     128,
	}
	tr := StationToTrack(st)
	for _, k := range []string{"createdAt", "updatedAt"} {
		v, ok := tr[k]
		if !ok {
			t.Fatalf("track missing %q", k)
		}
		switch n := v.(type) {
		case int64:
			if n <= 0 {
				t.Fatalf("%s = %d, want positive unix seconds", k, n)
			}
		case int:
			if n <= 0 {
				t.Fatalf("%s = %d, want positive unix seconds", k, n)
			}
		default:
			t.Fatalf("%s type = %T, want int", k, v)
		}
	}
}

// TestResolveGUIDRoundTrip 保证 FakeGUID 生成的 32-hex 能被 ResolveGUID 反查回 real guid。
// 回归点：旧版 ResolveGUID 用 md5Hex(guidPrefix+sid) 反查，漏了 FakeGUID 的 "fnradio::" salt，永远反查不到。
func TestResolveGUIDRoundTrip(t *testing.T) {
	sid := "d1a54d2e-623e-4970-ab11-35f7b56c5ec3"
	realGUID := RadioGUID(sid) // online:radio:<sid>
	fake := FakeGUID(realGUID) // 前端播放时携带的 track.id

	got := ResolveGUID(fake, []string{sid})
	if got != realGUID {
		t.Fatalf("ResolveGUID(%q) = %q, want %q", fake, got, realGUID)
	}

	// 已知 sid 列表为空时应原样返回（反查不到，走透传，属预期兜底）。
	if ResolveGUID(fake, nil) != fake {
		t.Fatalf("ResolveGUID with empty knownSids should return candidate unchanged")
	}
}
