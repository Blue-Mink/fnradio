package relay

import (
    "encoding/json"
    "net/http"
    "net/http/httptest"
    "strings"
    "testing"

    "github.com/Blue-Mink/fnradio/internal/core"
)

// TestCNGroupsInjected 验证虚拟歌单注入了中国电台全部分组，且与首页 CNGroupCounts 双向一致。
func TestCNGroupsInjected(t *testing.T) {
    r := &Relay{}
    // 初始化必要 map（virtualPlaylistVOs 会读 r.tags/r.countries 等，空即可）
    r.stations = map[string]map[string]any{}
    vos := r.virtualPlaylistVOs()

    // 收集注入的 cn 分组
    injected := map[string]map[string]any{}
    for _, v := range vos {
        g := v["guid"].(string)
        if strings.HasPrefix(g, CNGUIDPrefix) {
            name := strings.TrimPrefix(g, CNGUIDPrefix)
            injected[name] = v
        }
    }

    // 首页分组（真身）
    home := core.CNGroupCounts()
    if len(home) == 0 {
        t.Skip("CNStations 尚无缓存（联网拉取未完成），跳过数量断言")
    }
    if len(injected) != len(home) {
        t.Errorf("注入 cn 分组数=%d 首页=%d 不一致", len(injected), len(home))
    }
    for name, n := range home {
        v, ok := injected[name]
        if !ok {
            t.Errorf("首页分组 %q 未注入飞牛音乐歌单", name)
            continue
        }
        if v["trackCount"].(int) != n {
            t.Errorf("分组 %q 台数 注入=%d 首页=%d", name, v["trackCount"].(int), n)
        }
        cov := v["coverId"].(string)
        if cov != CNCoverID+"-"+name {
            t.Errorf("分组 %q 封面ID=%q 期望=%q", name, cov, CNCoverID+"-"+name)
        }
        if !strings.Contains(v["name"].(string), "中国电台") {
            t.Errorf("分组 %q 歌单名未含中国电台: %s", name, v["name"].(string))
        }
    }
    // 反向：注入的不在首页（多注水）
    for name := range injected {
        if _, ok := home[name]; !ok {
            t.Errorf("注入分组 %q 首页不存在", name)
        }
    }
}

// TestCNDetailNotShadowedByCountry 验证 fnradio-cn- 分组不会被 fnradio- 国家前缀抢先匹配。
func TestCNDetailNotShadowedByCountry(t *testing.T) {
    r := &Relay{}
    r.stations = map[string]map[string]any{}
    // detail handler：cn guid 应返回 cn 歌单名（含"中国电台"），而非国家歌单
    rec := httptest.NewRecorder()
    req := httptest.NewRequest("GET", "/music/api/v1/playlist/detail?guid="+CNGUIDPrefix+"央广", nil)
    r.handlePlaylistDetail(rec, req)
    var d map[string]any
    if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil {
        t.Fatalf("detail json err: %v, body=%s", err, rec.Body.String())
    }
    data, _ := d["data"].(map[string]any)
    name, _ := data["name"].(string)
    if !strings.Contains(name, "中国电台") {
        t.Errorf("detail 分组名未走 cn 分支(疑似被 country 抢先): %q", name)
    }
    if rec.Code != http.StatusOK {
        t.Errorf("detail status=%d", rec.Code)
    }
}
