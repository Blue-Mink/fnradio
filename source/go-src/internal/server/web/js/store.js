/* store.js — localStorage 持久化：收藏 / 历史 / 主题 / 语言 */
(function (global) {
  'use strict';

  const KEY_FAV = 'gr.favorites.v1';
  const KEY_HIST = 'gr.history.v1';
  const KEY_THEME = 'gr.theme.v1';
  const KEY_LANG = 'gr.lang.v1';
  const KEY_MANUAL = 'gr.manual.v1';
  const KEY_ORDER = 'gr.order.v1';
  const KEY_BLACK = 'gr.blacklist.v1';
  const KEY_HIDDEN = 'gr.hidden.v1';
  const KEY_CATFAV = 'gr.catfav.v1';
  const KEY_CATBLACK = 'gr.catblack.v1';

  function read(key, fallback) {
    try {
      const v = localStorage.getItem(key);
      return v === null ? fallback : JSON.parse(v);
    } catch (e) { return fallback; }
  }
  function write(key, val) {
    try { localStorage.setItem(key, JSON.stringify(val)); } catch (e) {}
  }

  /* ---------- 收藏 ---------- */
  const favorites = {
    list() {
      const list = read(KEY_FAV, []);
      return Array.isArray(list) ? list : [];
    },
    has(uuid) {
      return this.list().some(function (s) { return s.stationuuid === uuid; });
    },
    toggle(station) {
      const list = this.list();
      const i = list.findIndex(function (s) { return s.stationuuid === station.stationuuid; });
      if (i >= 0) { list.splice(i, 1); }
      else { list.unshift(Object.assign({ addedAt: Date.now() }, station)); }
      write(KEY_FAV, list);
      return i < 0; // 返回是否变为「已收藏」
    },
    remove(uuid) {
      write(KEY_FAV, this.list().filter(function (s) { return s.stationuuid !== uuid; }));
    },
  };

  /* ---------- 历史 ---------- */
  const history = {
    list() {
      const list = read(KEY_HIST, []);
      return Array.isArray(list) ? list : [];
    },
    add(station) {
      const list = this.list().filter(function (s) { return s.stationuuid !== station.stationuuid; });
      list.unshift({ station: station, timestamp: Date.now() });
      write(KEY_HIST, list.slice(0, 200)); // 上限 200 条
    },
    clear() { write(KEY_HIST, []); },
  };

  /* ---------- 黑名单 ---------- */
  const blacklist = {
    list() {
      const list = read(KEY_BLACK, []);
      return Array.isArray(list) ? list : [];
    },
    has(uuid) {
      return this.list().some(function (s) { return s.stationuuid === uuid; });
    },
    add(station) {
      const list = this.list();
      if (list.some(function (s) { return s.stationuuid === station.stationuuid; })) return;
      list.unshift(Object.assign({ addedAt: Date.now() }, station));
      write(KEY_BLACK, list);
      // 拉黑的同时从收藏里移除
      favorites.remove(station.stationuuid);
    },
    remove(uuid) {
      write(KEY_BLACK, this.list().filter(function (s) { return s.stationuuid !== uuid; }));
    },
  };

  /* ---------- 首页隐藏分类卡 ---------- */
  // 隐藏的分类卡（长按删除后不再展示）。结构：{group: [key,...]}
  const hiddenCats = {
    list() {
      const map = read(KEY_HIDDEN, {});
      return (map && typeof map === 'object' && !Array.isArray(map)) ? map : {};
    },
    has(group, key) {
      const arr = this.list()[group] || [];
      return arr.indexOf(key) >= 0;
    },
    add(group, key) {
      const map = this.list();
      const arr = map[group] || [];
      if (arr.indexOf(key) < 0) { arr.push(key); map[group] = arr; write(KEY_HIDDEN, map); }
    },
    remove(group, key) {
      const map = this.list();
      const arr = (map[group] || []).filter(function (k) { return k !== key; });
      if (arr.length) map[group] = arr; else delete map[group];
      write(KEY_HIDDEN, map);
    },
    clear() { write(KEY_HIDDEN, {}); },
  };

  /* ---------- 手动添加电台 ---------- */
  const manual = {
    list() {
      const list = read(KEY_MANUAL, []);
      return Array.isArray(list) ? list : [];
    },
    add(station) {
      const list = this.list();
      if (list.some(function (s) { return s.url === station.url; })) return false;
      list.push(station);
      write(KEY_MANUAL, list);
      return true;
    },
    remove(uuid) {
      write(KEY_MANUAL, this.list().filter(function (s) { return s.stationuuid !== uuid; }));
    },
    // 构造一个可直接播放的手动电台对象（合成 stationuuid，走客户端直连流）
    make(name, url) {
      const id = 'manual-' + Date.now().toString(36) + '-' + Math.random().toString(36).slice(2, 7);
      return {
        stationuuid: id,
        name: name,
        url: url,
        url_resolved: url,
        country: '手动添加',
        source: 'manual',
        _manual: true,
      };
    },
  };

  /* ---------- 首页分组排序 ---------- */
  const order = {
    get(group) {
      const map = read(KEY_ORDER, {});
      const arr = (map && map[group]) || [];
      return Array.isArray(arr) ? arr : [];
    },
    set(group, keys) {
      const map = read(KEY_ORDER, {});
      map[group] = keys;
      write(KEY_ORDER, map);
    },
    // 按已存顺序排 card 列表；不在顺序里的（新出现的）排后面
    apply(group, cards, keyOf) {
      const saved = this.get(group);
      if (!saved.length) return cards;
      const byKey = {};
      cards.forEach(function (c) { byKey[keyOf(c)] = c; });
      const out = [];
      saved.forEach(function (k) { if (byKey[k]) { out.push(byKey[k]); delete byKey[k]; } });
      Object.keys(byKey).forEach(function (k) { out.push(byKey[k]); });
      return out;
    },
  };

  /* ---------- 主题 ---------- */
  const theme = {
    get() { return read(KEY_THEME, 'auto'); },
    set(mode) {
      write(KEY_THEME, mode);
      applyTheme(mode);
    },
  };

  function applyTheme(mode) {
    const root = document.documentElement;
    if (mode === 'light') { root.setAttribute('data-theme', 'light'); }
    else if (mode === 'dark') { root.setAttribute('data-theme', 'dark'); }
    else { root.removeAttribute('data-theme'); }
    // 更新 theme-color
    const isDark = mode === 'dark' ||
      (mode === 'auto' && window.matchMedia('(prefers-color-scheme: dark)').matches);
    const meta = document.querySelector('meta[name="theme-color"]');
    if (meta) meta.setAttribute('content', isDark ? '#000000' : '#f2f2f7');
  }

  /* ---------- 语言 ---------- */
  const lang = {
    get() { return read(KEY_LANG, 'zh'); },
    set(code) {
      write(KEY_LANG, code);
      i18n.setLang(code);
    },
  };

  /* ---------- 首页标签卡片：收藏 / 黑名单（与电台收藏分开） ---------- */
  function catList(key) { const l = read(key, []); return Array.isArray(l) ? l : []; }
  const catFav = {
    list() { return catList(KEY_CATFAV); },
    has(id) { return this.list().some(function (x) { return x.id === id; }); },
    toggle(item) {
      const l = this.list();
      const i = l.findIndex(function (x) { return x.id === item.id; });
      if (i >= 0) l.splice(i, 1); else l.push(item);
      write(KEY_CATFAV, l);
      return i < 0;   // true = 已收藏
    },
    remove(id) { write(KEY_CATFAV, this.list().filter(function (x) { return x.id !== id; })); },
  };
  const catBlack = {
    list() { return catList(KEY_CATBLACK); },
    has(id) { return this.list().some(function (x) { return x.id === id; }); },
    add(item) {
      const l = this.list();
      if (!l.some(function (x) { return x.id === item.id; })) { l.push(item); write(KEY_CATBLACK, l); }
    },
    remove(id) { write(KEY_CATBLACK, this.list().filter(function (x) { return x.id !== id; })); },
  };

  global.store = { favorites: favorites, catFav: catFav, catBlack: catBlack, history: history, manual: manual, order: order, blacklist: blacklist, hiddenCats: hiddenCats, theme: theme, lang: lang, applyTheme: applyTheme };
})(window);
