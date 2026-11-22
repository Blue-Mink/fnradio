package core

import "testing"

// TestTaiwanGrouping 验证台湾电台归入独立「台湾」组、不再算港澳台/国家标签。
func TestTaiwanGrouping(t *testing.T) {
	body := `[
      {"name":"ICRT 台北","url_resolved":"http://example.com/icrt","favicon":"","votes":1,"clickcount":2},
      {"name":"飞碟电台","url_resolved":"http://example.com/ufo"},
      {"name":"香港商业台","url_resolved":"http://example.com/hk"}
    ]`
	out := map[string]map[string]any{}
	n := parseRBTw([]byte(body), out)
	if n != 3 {
		t.Fatalf("parseRBTw n=%d want 3", n)
	}
	for _, st := range out {
		if asStr(st["tags"]) != "台湾" {
			t.Errorf("台湾源台 tags=%q want 台湾", asStr(st["tags"]))
		}
		if asStr(st["countrycode"]) != "CN" || asStr(st["country"]) != "中国" {
			t.Errorf("台湾源台 country=%q/%q 应在中国电台源下", asStr(st["country"]), asStr(st["countrycode"]))
		}
	}
	// cnGroupOf 映射：台湾 → 台湾（独立组），香港 → 港澳台
	if g := cnGroupOf("台湾"); g != "台湾" {
		t.Errorf("cnGroupOf(台湾)=%q want 台湾", g)
	}
	if g := cnGroupOf("香港"); g != "港澳台" {
		t.Errorf("cnGroupOf(香港)=%q want 港澳台", g)
	}
	// yn: cnRBGroup 名称含 taiwan/台湾 → 台湾
	if g := cnRBGroup("Taiwan News", "news"); g != "台湾" {
		t.Errorf("cnRBGroup(Taiwan News)=%q want 台湾", g)
	}
	if g := cnRBGroup("香港台", ""); g != "港澳台" {
		t.Errorf("cnRBGroup(香港台)=%q want 港澳台", g)
	}
	// CNGroupOrder 含台湾、且只出现一次
	cnt := 0
	for _, g := range CNGroupOrder {
		if g == "台湾" {
			cnt++
		}
	}
	if cnt != 1 {
		t.Errorf("CNGroupOrder 台湾 出现 %d 次 want 1", cnt)
	}
}

// TestHKMOGrouping 验证香港/澳门源归入「港澳台」组、中国电台源下。
func TestHKMOGrouping(t *testing.T) {
	body := `[
      {"name":"RTHK 香港电台","url_resolved":"http://example.com/rthk"},
      {"name":"澳门广播","url_resolved":"http://example.com/macau"}
    ]`
	for _, tc := range []struct {
		name  string
		parse func([]byte, map[string]map[string]any) int
	}{{"HK", parseRBHK}, {"MO", parseRBMO}} {
		out := map[string]map[string]any{}
		if n := tc.parse([]byte(body), out); n != 2 {
			t.Errorf("%s n=%d want 2", tc.name, n)
		}
		for _, st := range out {
			if asStr(st["tags"]) != "港澳台" {
				t.Errorf("%s 源台 tags=%q want 港澳台", tc.name, asStr(st["tags"]))
			}
			if asStr(st["countrycode"]) != "CN" {
				t.Errorf("%s 源台 countrycode=%q want CN", tc.name, asStr(st["countrycode"]))
			}
		}
	}
	// cnGroupOf: 港澳台本身应保持港澳台（新增的 HK/MO 台 tags 就是它）
	if g := cnGroupOf("港澳台"); g != "港澳台" {
		t.Errorf("cnGroupOf(港澳台)=%q want 港澳台", g)
	}
	if g := cnGroupOf("澳门"); g != "港澳台" {
		t.Errorf("cnGroupOf(澳门)=%q want 港澳台", g)
	}
}
