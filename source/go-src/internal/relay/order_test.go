package relay

import (
    "strings"
    "testing"
    "time"
)

// TestPlaylistOrderSkeleton 用桩数据验证注入顺序骨架：热门→流派→[中国]→年代→国家→语种。
// 中国组依赖 core 全局缓存，测试进程无缓存时不产生，故其位置由源码/detail 真机验证覆盖。
func TestPlaylistOrderSkeleton(t *testing.T) {
    now := time.Now()
    r := &Relay{
        stations:   map[string]map[string]any{},
        tags:       []map[string]any{{"name": "jazz", "stationcount": 10}},
        tagsTS:     now,
        decades:    []map[string]any{{"name": "80s", "stationcount": 10}},
        decadesTS:  now,
        countries:  []map[string]any{{"iso_3166_1": "US", "name": "USA", "stationcount": 100}},
        countriesTS: now,
        languages:  []map[string]any{{"name": "english", "stationcount": 100}},
        languagesTS: now,
    }
    vos := r.virtualPlaylistVOs()

    var seq []string
    for _, v := range vos {
        g := v["guid"].(string)
        name, _ := v["name"].(string)
        switch {
        case g == VirtualPlaylistGUID:
            if len(seq)==0 { seq = append(seq, "hot") }
        case strings.HasPrefix(g, CNGUIDPrefix):
            seq = append(seq, "cn")
        case strings.HasPrefix(g, TagGUIDPrefix):
            if strings.Contains(name, "年代") { seq = append(seq, "decade") } else { seq = append(seq, "tag") }
        case strings.HasPrefix(g, LanguageGUIDPrefix):
            seq = append(seq, "lang")
        case strings.HasPrefix(g, CountryGUIDPrefix):
            seq = append(seq, "country")
        }
    }
    var cat []string
    for _, x := range seq {
        if len(cat)==0 || cat[len(cat)-1]!=x { cat = append(cat, x) }
    }
    t.Logf("注入类别顺序: %v", cat)
    idx := func(n string) int { for i,x:=range cat { if x==n { return i } }; return -1 }
    iHot,iTag,iDec,iCtry,iLang := idx("hot"),idx("tag"),idx("decade"),idx("country"),idx("lang")
    if !(iHot>=0 && iHot<iTag && iTag<iDec && iDec<iCtry && iCtry<iLang) {
        t.Errorf("顺序不符: hot=%d tag=%d decade=%d country=%d lang=%d", iHot,iTag,iDec,iCtry,iLang)
    }
    // 若 cn 组产生（core 缓存热），断言它在 tag 之后、decade 之前
    if iCN := idx("cn"); iCN >= 0 {
        if !(iTag < iCN && iCN < iDec) {
            t.Errorf("中国组位置错误: tag=%d cn=%d decade=%d", iTag,iCN,iDec)
        }
    } else {
        t.Logf("cn 组未产生（测试进程无 core 缓存），其位置由源码顺序 + 真机 detail 31/31 覆盖")
    }
}
