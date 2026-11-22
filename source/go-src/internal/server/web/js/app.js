/* app.js — 主逻辑：视图路由 + 渲染 + 事件绑定 + 播放器 UI 联动 */
(function () {
  'use strict';

  /* 无台标默认占位图：与飞牛音乐侧同源的广播塔 PNG（后端 /gr-default-cover.png = cover.DefaultCoverPNG()） */
  function defaultCoverUrl() { return (window.api && window.api.defaultCoverUrl) || '/gr-default-cover.png'; }

  /* ---------- 状态 ---------- */
  let currentView = 'home';
  let _histReplaying = false;   // hist-back: popstate 回放中，switchView 不得再压栈
  const stationsCache = {};        // uuid -> station（点击时反查完整对象）
  let searchCountry = '';          // 选中国家码
  let searchTag = '';              // 选中标签
  let countries = [];              // 国家列表
  let tags = [];                   // 标签列表（前 N 常用）
  let searchTimer = null;
  let suppressCardClick = false;   // 拖拽/长按结束后吃掉那一次 click
  let cardDelTimer = null;         // 删除叉自动收起计时
  let cardClickTimer = null;       // suppressCardClick 的兜底清理
  let delJustShown = 0;           // 长按出叉时间戳（短保护窗）

  /* ---------- DOM ---------- */
  const $ = function (id) { return document.getElementById(id); };

  /* ---------- 工具 ---------- */
  function esc(s) {
    return String(s == null ? '' : s)
      .replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;').replace(/'/g, '&#39;');
  }

  // 颜色按「组内 key 字面序」分配：与渲染顺序无关，拖动/刷新都不变色；相邻卡不撞色
  const HUE_CACHE = {};
  function hueFor(group, keys) {
    const id = String(group || 'misc');
    if (!HUE_CACHE[id]) {
      const sorted = keys.slice().sort(function (a, b) {
        return String(a).localeCompare(String(b));
      });
      const map = {};
      sorted.forEach(function (k, i) { map[String(k)] = i % 6; });
      HUE_CACHE[id] = map;
    }
    return HUE_CACHE[id];
  }

  function stationOf(uuid) { return stationsCache[uuid]; }

  // 黑名单过滤
  function notBlacklisted(station) {
    return !(station && station.stationuuid && store.blacklist.has(station.stationuuid));
  }
  function filterBlacklisted(list) {
    return (list || []).filter(notBlacklisted);
  }

  // 封面：有 favicon 渲染 img（失败回退首字母占位），无 favicon 直接占位
  function coverHtml(station) {
    // 无台标时统一默认占位图（广播塔 SVG；飞牛音乐侧同一图标由后端 tower.png 提供）
    const ph = '<span class="ph"><img src="' + defaultCoverUrl() + '" alt="" onerror="this.remove()"></span>';
    const url = coverUrl(station);
    if (!url) return ph;
    return ph + '<img src="' + esc(url) + '" alt="" loading="lazy" onerror="this.remove()">';
  }

  /* ---------- 连通状态圆点 ---------- */
  // host 口径与后端 core.StreamHost 一致：小写 hostname（不含端口）
  function streamHost(st) {
    try {
      const u = new URL(st.url_resolved || st.url || '');
      return u.hostname.toLowerCase();
    } catch (e) { return ''; }
  }

  function connDotHtml() {
    if (api.mode() === 'direct') return '';
    return '<span class="st-dot pending" title="' + esc(i18n.t('conn.pending')) + '"></span>';
  }

  let connDotsBusy = false;
  // 收集当前列表电台的流 URL 批量查连通状态，回填圆点颜色
  function refreshConnDots() {
    if (connDotsBusy || api.mode() === 'direct') return;
    const dots = document.querySelectorAll('.station .st-dot');
    if (!dots.length) return;
    const uuidHost = {};
    const hostURL = {};
    dots.forEach(function (d) {
      const el = d.closest('.station');
      const uuid = el && el.getAttribute('data-uuid');
      const st = stationOf(uuid);
      if (!st) return;
      const h = streamHost(st);
      if (!h) { d.classList.add('hide'); return; }
      uuidHost[uuid] = h;
      if (!hostURL[h]) hostURL[h] = st.url_resolved || st.url || '';
    });
    const urls = Object.keys(hostURL).map(function (h) { return hostURL[h]; }).filter(Boolean);
    if (!urls.length) return;
    connDotsBusy = true;
    api.connStatuses(urls).then(function (map) {
      connDotsBusy = false;
      if (!map) return;
      document.querySelectorAll('.station .st-dot').forEach(function (d) {
        const el = d.closest('.station');
        const h = el && uuidHost[el.getAttribute('data-uuid')];
        const s = h && map[h];
        if (!s) return;
        d.className = 'st-dot ' + s;
        d.setAttribute('title', i18n.t('conn.' + s));
      });
    }).catch(function () { connDotsBusy = false; });
  }

  // 电台信息行：国家 · 语言(取首个) · 编码 · 码率
  function stationInfo(station) {
    const parts = [];
    if (station.country) parts.push(station.country);
    if (station.language) parts.push(String(station.language).split(',')[0].trim());
    if (station.codec) parts.push(station.codec.toUpperCase());
    if (station.bitrate) parts.push(station.bitrate + 'kbps');
    return parts.join(' · ');
  }

  function stationHtml(station, opts) {
    opts = opts || {};
    const uuid = station.stationuuid;
    stationsCache[uuid] = station;
    const playing = player.state.current && player.state.current.stationuuid === uuid;
    const info = stationInfo(station);
    const tag = station.tags ? String(station.tags).split(',')[0].trim() : '';
    const tagChip = tag && !opts.noTag
      ? '<span class="tag-chip">' + esc(tag) + '</span>' : '';
    const playIcon = playing
      ? '<svg width="28" height="28"><use href="#i-pause"/></svg>'
      : '<svg width="28" height="28"><use href="#i-play"/></svg>';
    const inner =
      '<div class="station' + (playing ? ' playing' : '') + '" data-uuid="' + esc(uuid) + '">' +
        '<div class="cover">' + coverHtml(station) + '</div>' +
        '<div class="meta">' +
          '<div class="name">' + esc(station.name) + connDotHtml() + '</div>' +
          '<div class="info">' + esc(info) + tagChip + '</div>' +
        '</div>' +
        '<button class="play" data-action="play" aria-label="播放">' + playIcon + '</button>' +
      '</div>';
    if (opts.noSwipe) return inner;
    const actions =
      '<div class="station-actions">' +
        '<button class="sact sact-fav" data-action="fav"><svg width="17" height="17"><use href="#i-heart"/></svg><span>' + esc(i18n.t('station.fav')) + '</span></button>' +
        '<button class="sact sact-black" data-action="black"><svg width="17" height="17"><use href="#i-ban"/></svg><span>' + esc(i18n.t('station.blacklist')) + '</span></button>' +
      '</div>';
    return '<div class="station-wrap" data-uuid="' + esc(uuid) + '">' + actions + inner + '</div>';
  }

  function emptyHtml(title, sub) {
    return '<div class="empty"><div class="e-icon"><svg width="44" height="44" style="color:var(--label-3)"><use href="#i-music"/></svg></div>' +
      '<div class="e-title">' + esc(title) + '</div>' +
      '<div class="e-sub">' + esc(sub) + '</div></div>';
  }

  function skeletonHtml(n) {
    let s = '';
    for (let i = 0; i < (n || 5); i++) {
      s += '<div class="station"><div class="skeleton sk-cover"></div>' +
        '<div class="meta" style="flex:1;display:flex;flex-direction:column;gap:8px">' +
        '<div class="skeleton sk-line" style="width:60%"></div>' +
        '<div class="skeleton sk-line" style="width:40%"></div></div></div>';
    }
    return s;
  }

  /* ---------- 播放器 UI 联动 ---------- */
  function updatePlayerUI() {
    const st = player.state;
    const bar = $('player-bar');
    const sheet = $('player-sheet');
    const hasStation = !!st.current;

    bar.classList.toggle('hidden', !hasStation);

    if (!hasStation) return;

    // 迷你条
    const cover = $('pb-cover');
    if (st.current !== lastCoverStation) { cover.innerHTML = coverHtml(st.current); lastCoverStation = st.current; }
    $('pb-name').textContent = st.current.name;
    $('pb-sub').textContent = playerSubtitle(st);
    const iconUse = $('pb-toggle-icon');
    iconUse.setAttribute('href', st.playing ? '#i-pause' : '#i-play');
    const favBtn = $('pb-fav');
    if (favBtn) {
      const on = store.favorites.has(st.current.stationuuid);
      favBtn.querySelector('use').setAttribute('href', on ? '#i-heart-fill' : '#i-heart');
      favBtn.classList.toggle('on', on);
    }

    // 全屏 sheet
    const sCover = $('ps-cover');
    if (st.current !== lastSheetStation) { sCover.innerHTML = coverHtml(st.current); lastSheetStation = st.current; }
    $('ps-name').textContent = st.current.name;
    $('ps-sub').textContent = stationInfo(st.current);
    const psIcon = $('ps-toggle-icon');
    psIcon.setAttribute('href', st.playing ? '#i-pause' : '#i-play');
    $('ps-toggle').classList.toggle('playing', !!st.playing);
    const favIcon = $('ps-fav-icon');
    favIcon.setAttribute('href', store.favorites.has(st.current.stationuuid) ? '#i-heart-fill' : '#i-heart');
    if (store.favorites.has(st.current.stationuuid)) {
      $('ps-fav').style.color = 'var(--red)';
    } else {
      $('ps-fav').style.color = '';
    }

    // 刷新列表里的 playing 高亮（当前视图）
    refreshStationHighlight();
  }
  let lastCoverStation = null;
  let lastSheetStation = null;

  function playerSubtitle(st) {
    if (st.error) return i18n.t('player.error');
    if (st.loading) return i18n.t('player.loading');
    if (st.playing) return stationInfo(st.current);
    return i18n.t('player.idle');
  }

  // 更新列表里所有 station 的 playing 高亮与图标
  function refreshStationHighlight() {
    const cur = player.state.current ? player.state.current.stationuuid : null;
    document.querySelectorAll('.station').forEach(function (el) {
      const uuid = el.getAttribute('data-uuid');
      const on = uuid === cur;
      el.classList.toggle('playing', on);
      // 只刷新主播放键；收藏/黑名单里的 .play.ghost 是次要动作，不能改成播放图标或缩小。
      const btn = el.querySelector('.play:not(.ghost)');
      if (btn) {
        const svg = btn.querySelector('svg');
        const use = svg && svg.querySelector('use');
        if (svg) { svg.setAttribute('width', '28'); svg.setAttribute('height', '28'); }
        if (use) use.setAttribute('href', on ? '#i-pause' : '#i-play');
      }
    });
  }


  /* ---------- 首页标签卡片：收藏 / 拉黑 / 打开 ---------- */
  // 双击收藏窗口：单击延后 320ms 执行导航，第二次点击取消并收藏
  let lastCatTap = { id: '', at: 0, timer: null };
  let lastFavTap = { id: '', at: 0, timer: null };  // 收藏页标签卡双击取消收藏
  function runCatCardAction(el) {
    const action = el.getAttribute('data-action');
    if (action === 'random') { playRandom(); return; }
    if (action === 'hot') { openCategory('hot', 'hot', i18n.t('home.hot')); return; }
    if (action === 'manual-add') { switchView('settings'); return; }
    if (action === 'manual-play') {
      const uuid = el.getAttribute('data-uuid');
      const st = manualStationList().find(function (s) { return s.stationuuid === uuid; });
      if (st) playStation(st);
      return;
    }
    if (action === 'cat') {
      const type = el.getAttribute('data-type') || 'genre';
      const title = el.getAttribute('data-title') || '';
      // 记下点开的这张卡 + 它当时的视口位置，返回时精确回到这张卡（焦点不丢）
      homeAnchor = {
        group: el.getAttribute('data-catgroup') || '',
        key: el.getAttribute('data-key') || '',
        offsetTop: el.getBoundingClientRect().top,
      };
      if (type === 'cn') { openCategory('cn', el.getAttribute('data-cngroup') || '', title); return; }
      if (type === 'country') openCategory('country', el.getAttribute('data-code') || '', title);
      else if (type === 'language') openCategory('language', el.getAttribute('data-lang') || '', title);
      else if (type === 'decade') openCategory('decade', el.getAttribute('data-tag') || '', title);
      else openCategory('genre', el.getAttribute('data-tag') || '', title);
      return;
    }
  }
  function catCardId(card) {
    return 'cat:' + (card.getAttribute('data-catgroup') || '') + ':' + (card.getAttribute('data-key') || '');
  }
  function catCardItem(card) {
    const a = card.getAttribute('data-action') || '';
    const type = card.getAttribute('data-type') || '';
    return {
      id: catCardId(card),
      group: card.getAttribute('data-catgroup') || '',
      key: card.getAttribute('data-key') || '',
      action: a,
      type: type,
      tag: card.getAttribute('data-tag') || '',
      code: card.getAttribute('data-code') || '',
      lang: card.getAttribute('data-lang') || '',
      title: card.getAttribute('data-title') || '',
      uuid: card.getAttribute('data-uuid') || '',
      name: (card.querySelector('.cc-name') ? card.querySelector('.cc-name').textContent : ''),
    };
  }
  function refreshCatCardFav(card) {
    if (!card) return;
    card.classList.toggle('is-catfav', store.catFav.has(catCardId(card)));
  }
  function refreshAllCatCardFav() {
    document.querySelectorAll('.cat-card').forEach(refreshCatCardFav);
  }
  // 收藏页：标签卡片与首页同款彩色小卡片（同尺寸 / 同渐变规则）
  function favCatCardHtml(it) {
    const name = it.name || it.title || it.key || '';
    const sub = it.title && it.title !== name ? it.title : i18n.t('prefs.catfav');
    const heart = '<span class="cc-heart" aria-hidden="true"><svg viewBox="0 0 24 24"><use href="#i-heart-fill"/></svg></span>';
    return '<button class="cat-card fav-card is-catfav" data-hue="' + favHue(it.id) + '" data-action="catfav-open" data-catid="' + esc(it.id) + '" data-title="' + esc(name) + '">' +
      '<span class="cc-text"><span class="cc-name">' + esc(name) + '</span><span class="cc-count">' + esc(sub) + '</span></span>' +
      '<span class="cc-icon-wrap">' + heart + '<span class="cc-icon"><svg width="18" height="18"><use href="#i-music"/></svg></span></span>' +
    '</button>';
  }
  function blackCatCardHtml(it) {
    const name = it.name || it.title || it.key || '';
    return '<button class="cat-card fav-card fav-card-ban" data-hue="6" data-action="catblack-restore" data-catid="' + esc(it.id) + '" data-title="' + esc(name) + '">' +
      '<span class="cc-text"><span class="cc-name">' + esc(name) + '</span><span class="cc-count">' + esc(i18n.t('catblack.restore')) + '</span></span>' +
      '<span class="cc-icon-wrap"><span class="cc-icon"><svg width="18" height="18"><use href="#i-ban"/></svg></span></span>' +
    '</button>';
  }
  // 收藏页小卡片按 id 稳定取色，和首页 data-hue 渐变一致
  function favHue(id) {
    let n = 0; const s = String(id || '');
    for (let i = 0; i < s.length; i++) n = (n * 31 + s.charCodeAt(i)) >>> 0;
    return n % 6;
  }

  function openCatCardItem(it) {
    if (!it) return;
    const a = it.action, type = it.type;
    if (a === 'random') { playRandom(); return; }
    if (a === 'hot') { openCategory('hot', 'hot', i18n.t('home.hot')); return; }
    if (a === 'cn') { openCategory('cn', it.key || '', it.name || it.title); return; }
    if (a === 'cat') {
      if (type === 'country') openCategory('country', it.code || '', it.name || it.title);
      else if (type === 'language') openCategory('language', it.lang || '', it.name || it.title);
      else if (type === 'decade') openCategory('decade', it.tag || '', it.name || it.title);
      else openCategory('genre', it.tag || '', it.name || it.title);
      return;
    }
    if (a === 'manual-play') {
      const st = manualStationList().find(function (s) { return s.stationuuid === it.uuid; });
      if (st) playStation(st);
      return;
    }
    if (a === 'manual-add') { switchView('settings'); return; }
    switchView('home');
  }
  function toastCat(msg) {
    let el = $('cat-toast');
    if (!el) {
      el = document.createElement('div');
      el.id = 'cat-toast'; el.className = 'cat-toast';
      document.body.appendChild(el);
    }
    el.textContent = msg;
    el.classList.add('show');
    clearTimeout(el._timer);
    el._timer = setTimeout(function () { el.classList.remove('show'); }, 1600);
  }

  /* ---------- 视图切换 ---------- */
  function switchView(name, noPush) {
    // hist-back: 视图真正变化且非回放时压栈；同视图刷新(name===currentView)不压
    if (!noPush && name !== currentView && window.history && window.history.pushState) {
      try { window.history.pushState({ fnv: name }, '', '#/' + name); } catch (e) {}
    }
    hideAllDelete();
    saveScroll(currentView);   // 先记旧视图位置，再切
    const fromView = currentView;
    currentView = name;
    document.querySelectorAll('.view').forEach(function (v) {
      v.classList.toggle('active', v.getAttribute('data-view') === name);
    });
    document.querySelectorAll('.tab-item').forEach(function (t) {
      t.classList.toggle('active', t.getAttribute('data-tab') === name);
    });
    // 更新标题 + 返回按钮（分类详情页显示返回键，标题为分类名）
    const isCat = name === 'category';
    const isSub = isCat || name === 'guide';   // 子页面：显示返回键
    if (isCat && currentCategory) {
      $('page-title').textContent = currentCategory.title;
    } else {
      $('page-title').textContent = i18n.t('page.' + name);
    }
    const backBtn = $('btn-back');
    if (backBtn) {
      backBtn.hidden = !isSub;
      backBtn.setAttribute('data-back', name === 'guide' ? 'settings' : 'home');
    }
    // 懒渲染对应视图
    if (name === 'favorites') renderPreferences();
    if (name === 'history') renderHistory();
    if (name === 'settings') renderSettings();
    if (name === 'guide') renderGuide();
    if (name === 'home') renderHome();
    if (name === 'search' && !$('search-result-list').children.length) doSearch(); // 首次进搜索页自动出热门
    // 滚动位置记忆：返回时恢复原位（焦点回到原来那张卡）
    restoreScroll(name, fromView);
  }

  // 各视图滚动位置记忆 + 来源卡锚点（首页滚到哪张卡，返回就回哪张卡）
  const scrollMemo = {};
  let homeAnchor = null;   // {group, key} 进分类前点开的那张卡
  function saveScroll(view) {
    if (!view) return;
    const y = window.scrollY || document.scrollingElement.scrollTop || 0;
    if (y > 0) scrollMemo[view] = y;
  }
  // 找到锚点卡元素（data-catgroup + data-key 匹配）
  function findAnchorCard(a) {
    if (!a) return null;
    const cards = document.querySelectorAll('.cat-card');
    for (let i = 0; i < cards.length; i++) {
      const c = cards[i];
      if (c.getAttribute('data-catgroup') === a.group && c.getAttribute('data-key') === a.key) return c;
    }
    return null;
  }
  function restoreScroll(view, fromView) {
    const y = scrollMemo[view] || 0;
    // 锚点只在「从分类列表返回首页」时生效：从其它页面回首页不该被旧锚点劫持
    const anchor = (view === 'home' && fromView === 'category') ? homeAnchor : null;
    const useAnchor = !!anchor;
    const apply = function () {
      if (useAnchor) {
        const el = findAnchorCard(anchor);
        if (el) {
          // 按点击时的视口偏移精确还原（不依赖 scrollIntoView 的居中语义）
          const scrollNow = window.scrollY || document.scrollingElement.scrollTop || 0;
          const absTop = el.getBoundingClientRect().top + scrollNow;
          const target = Math.max(0, Math.round(absTop - (anchor.offsetTop || 0)));
          window.scrollTo({ top: target, behavior: 'auto' });
          return;
        }
      }
      window.scrollTo({ top: y, behavior: 'auto' });
    };
    // 双 rAF + 延时兜底：首页渲染后 DOM 还会重排一次（排序记忆），需再定位一次
    requestAnimationFrame(function () {
      requestAnimationFrame(function () {
        apply();
        setTimeout(apply, 120);
        setTimeout(apply, 400);
      });
    });
    // 锚点一次性：用过即失效，避免以后回首页被旧锚点劫持
    if (useAnchor) homeAnchor = null;
  }

  /* ---------- Home ---------- */
  // 首页分组分类（relay /gr-cats 返回）：genres/decades/countries/languages
  let homeCats = { genres: [], decades: [], countries: [], languages: [] };

  // 分类卡显示名：中文用 relay 标签（与飞牛音乐一致），英文用 i18n 翻译/原名
  function catLabel(name, label) {
    if (i18n.lang() === 'zh') {
      return (label && label !== name) ? label : name;
    }
    const key = 'tag.' + name;
    const t = i18n.t(key);
    return t !== key ? t : name;
  }

  // 分类卡图标：优先用 relay 返回的专属 SVG（与飞牛音乐歌单封面同源），无则回退音符。
  // 彩色图标在渐变彩卡上看不清，统一改 white/currentColor；剥离 width/height 交给 CSS。
  function catIcon(svg) {
    if (!svg) return '<svg width="18" height="18"><use href="#i-music"/></svg>';
    // 年代/语言徽章图标自带彩色圆底+白字：不做 currentColor 染色，否则白圆白字糊成一片。
    // 只做尺寸/class 归一化，保留原始 fill/stroke 颜色。
    var isBadge = /<text\b/i.test(svg);
    if (!isBadge) {
      svg = svg.replace(/(stroke|fill)="#[0-9a-fA-F]{3,8}"/g, '$1="currentColor"');
    }
    return svg.replace(/<svg([^>]*)>/i, function (m, attrs) {
      return '<svg' + attrs.replace(/\s*(width|height)="[^"]*"/gi, '') + ' class="cc-svg">';
    });
  }

  // 国家卡图标：圆形国旗（走 flagUrl，imgproxy 中转缓存；失败回退地球图标）
  function countryIcon(code) {
    const globe = '<svg width="18" height="18"><use href="#i-globe"/></svg>';
    if (!code) return globe;
    return globe + '<img class="cc-flag" src="' + esc(flagUrl(code)) + '" alt="" loading="lazy" onerror="this.remove()">';
  }

  // 通用分类卡（文字居左、图标居右、垂直居中）
  function catCardHtml(opts) {
    let dataAttr = '';
    const data = opts.data || {};
    Object.keys(data).forEach(function (k) {
      dataAttr += ' data-' + k + '="' + esc(String(data[k])) + '"';
    });
    // 电台数：卡片中央只显示数字；名称退为下方小字
    const sub = opts.sub
      ? '<span class="cc-count">' + esc(opts.sub) + '</span>' : '';
    const num = opts.num
      ? '<span class="cc-num">' + esc(opts.num) + '</span>' : '';
    // 可排序卡：整卡直接拖动；移除叉长按出现并自动收起（不再需要拖拽手柄）
    const reorderable = !!opts.handle;
    const del = reorderable
      ? '<span class="cc-del"><svg width="11" height="11"><use href="#i-x"/></svg><span class="cc-del-txt">' + esc(i18n.t('home.deleteConfirm')) + '</span></span>' : '';
    const hue = ((Number(opts.hue) % 6) + 6) % 6 || 0;
    const favId = 'cat:' + (opts.group || '') + ':' + (opts.key || '');
    const isFav = store.catFav.has(favId);
    const heart = '<span class="cc-heart" aria-hidden="true"><svg viewBox="0 0 24 24"><use href="#i-heart-fill"/></svg></span>';
    const black = '<span class="cc-black" data-role="catblack" aria-label="' + esc(i18n.t('catfav.banned')) + '"><svg width="11" height="11"><use href="#i-ban"/></svg></span>';
    return '<button class="cat-card' + (reorderable ? ' reorderable' : '') + (isFav ? ' is-catfav' : '') + '" data-hue="' + hue + '" data-action="' + esc(opts.action) + '"' +
      ' data-type="' + esc(opts.type || '') + '"' +
      ' data-key="' + esc(opts.key || '') + '"' +
      ' data-catgroup="' + esc(opts.group || '') + '"' +
      ' data-title="' + esc(opts.name || '') + '"' + dataAttr + '>' +
      '<span class="cc-text"><span class="cc-name">' + esc(opts.name) + '</span>' + sub + '</span>' + num +
      '<span class="cc-icon-wrap">' + heart + '<span class="cc-icon">' + (opts.iconSvg || '<svg width="18" height="18"><use href="#i-music"/></svg>') + '</span></span>' +
      del + black +
    '</button>';
  }

  // 卡片中央只显示电台数（纯数字，不带文案）
  function countSub(count) {
    const n = parseInt(count || 0, 10);
    return n > 0 ? n.toLocaleString() : '';
  }

  function setHomeGroup(id, html) {
    const el = $(id);
    if (el) el.innerHTML = html;
  }

  // 按已存顺序渲染一组分类卡（过滤已隐藏的卡）
  function renderCatGroup(group, cards, mapper) {
    const visible = cards.filter(function (c) { return !store.hiddenCats.has(group, mapper(c).key); });
    const keys = visible.map(function (c) { return mapper(c).key; });
    const hues = hueFor(group, keys);
    const ordered = store.order.apply(group, visible, function (c) { return mapper(c).key; });
    return ordered.map(function (c) {
      const o = mapper(c); o.hue = hues[String(o.key)] || 0; o.group = group; return catCardHtml(o);
    }).join('');
  }

  const DYNAMIC_GROUP_KEYS = ['popular', 'styles', 'electronic', 'talk', 'moods'];
  const GROUP_FOLD_KEY = 'gr.group-fold.v1';
  // fold key -> grid id: CN head uses cnradio but grid id is home-cn (legacy mismatch)
  const FOLD_GRID_IDS = { cnradio: 'home-cn', favorites: 'favorites-list', catfav: 'catfav-list', blacklist: 'blacklist-list', catblack: 'catblack-list'};
  function foldGridId(key) { return FOLD_GRID_IDS[key] || ('home-' + key); }
  function groupFolded(key) {
    try { const m = JSON.parse(localStorage.getItem(GROUP_FOLD_KEY) || '{}'); return !!(m && m[key]); }
    catch (e) { return false; }
  }
  function setGroupFolded(key, folded) {
    try {
      const m = JSON.parse(localStorage.getItem(GROUP_FOLD_KEY) || '{}') || {};
      m[key] = folded; localStorage.setItem(GROUP_FOLD_KEY, JSON.stringify(m));
    } catch (e) {}
  }
  function renderDynamicGroups() {
    const host = $('home-dynamic-groups');
    if (!host) return;
    const meta = homeCats._groups || [];
    const list = meta.length ? meta : DYNAMIC_GROUP_KEYS.map(function (k) { return {key: k}; });
    let html = '';
    list.forEach(function (g) {
      if (!(homeCats[g.key] || []).length) return;
      const folded = groupFolded(g.key);
      html += '<div class="group group-fold">' +
        '<button class="group-fold-head" data-foldgroup="' + esc(g.key) + '" aria-expanded="' + (folded ? 'false' : 'true') + '">' +
          '<span class="group-title">' + esc(i18n.t('group.' + g.key)) + '</span>' +
          '<span class="group-fold-chev' + (folded ? ' folded' : '') + '"></span>' +
        '</button>' +
        '<div class="cat-grid' + (folded ? ' folded' : '') + '" id="home-' + esc(g.key) + '"></div></div>';
    });
    host.innerHTML = html;
    list.forEach(function (g) {
      if (!$('home-' + g.key)) return;
      setHomeGroup('home-' + g.key, renderCatGroup(g.key, homeCats[g.key] || [], function (c) {
        return { action: 'cat', type: 'genre', key: c.name,
          name: catLabel(c.name, c.label), handle: true,
          num: countSub(c.count), iconSvg: catIcon(c.icon),
          data: { tag: c.name, label: c.label || '' } };
      }));
    });
  }

  function renderHome() {
    // 快速入口（随机 + 热门）：可拖动排序
    const quickCards = [
      { key: 'random', action: 'random', name: i18n.t('home.random'), sub: i18n.t('quick.randomSub'),
        iconSvg: '<svg width="18" height="18"><use href="#i-shuffle"/></svg>' },
      { key: 'hot', action: 'hot', name: i18n.t('home.hot'), sub: i18n.t('home.hotSub'),
        iconSvg: '<svg width="18" height="18"><use href="#i-flame"/></svg>' },
    ];
    setHomeGroup('home-quick', renderCatGroup('quick', quickCards, function (q) {
      return { action: q.action, type: 'quick', key: q.key, handle: true,
        name: q.name, sub: q.sub, iconSvg: q.iconSvg };
    }));

    renderDynamicGroups();

    setHomeGroup('home-decades', renderCatGroup('decades', homeCats.decades || [], function (c) {
      return { action: 'cat', type: 'decade', key: c.name, name: catLabel(c.name, c.label), handle: true,
        num: countSub(c.count), iconSvg: catIcon(c.icon), data: { tag: c.name, label: c.label || '' } };
    }));

    setHomeGroup('home-countries', renderCatGroup('countries', homeCats.countries || [], function (c) {
      return { action: 'cat', type: 'country', key: c.code, name: catLabel(c.name, c.label), handle: true,
        num: countSub(c.count), iconSvg: countryIcon(c.code), data: { code: c.code, label: c.name } };
    }));

    setHomeGroup('home-languages', renderCatGroup('languages', homeCats.languages || [], function (c) {
      var globe = '<svg width="18" height="18"><use href="#i-globe"/></svg>';
      return { action: 'cat', type: 'language', key: c.name, name: catLabel(c.name, c.label), handle: true,
        num: countSub(c.count), iconSvg: c.icon ? catIcon(c.icon) : globe,
        data: { lang: c.name, label: c.name } };
    }));

    setHomeGroup('home-manual', renderManualCards());
    applyStaticFoldState();
  }

  // 静态分组（年代/国家/语种/手动添加）折叠状态恢复：与动态分组共用 GROUP_FOLD_KEY
  function applyStaticFoldState() {
    ['cnradio', 'decades', 'countries', 'languages', 'manual', 'favorites', 'catfav', 'blacklist', 'catblack'].forEach(function (k) {
      const head = document.querySelector('.group-fold-head[data-foldgroup="' + k + '"]');
      const folded = groupFolded(k);
      if (head) {
        head.setAttribute('aria-expanded', folded ? 'false' : 'true');
        const chev = head.querySelector('.group-fold-chev');
        if (chev) chev.classList.toggle('folded', folded);
      }
      const grid = $(foldGridId(k));
      if (grid) grid.classList.toggle('folded', folded);
    });
  }

  // 拉取 relay 分组分类（流派/年龄/国家/语言）
  async function loadCategories() {
    try {
      const data = await api.categories();
      if (data && typeof data === 'object') {
        if (Array.isArray(data._groups)) homeCats._groups = data._groups;
        DYNAMIC_GROUP_KEYS.forEach(function (k) {
          if (Array.isArray(data[k])) homeCats[k] = data[k];
        });
        if (Array.isArray(data.decades)) homeCats.decades = data.decades;
        if (Array.isArray(data.countries)) homeCats.countries = data.countries;
        if (Array.isArray(data.languages)) homeCats.languages = data.languages;
      }
    } catch (e) {}
    renderHome();
    loadCnGroups();
  }

  /* ---------- 中国电台分组（/gr-cn 社区合集） ---------- */
  let cnMeta = null;   // {counts:{组名:台数}, order:[...]}
  const CN_MAIN_GROUPS = ['精选', '央广', '央视', '国广', '直辖市', '港澳台', '综合'];

  async function loadCnGroups() {
    cnMeta = await api.cnMeta();
    renderCnGroup();
  }

  function cnGroupCards() {
    if (!cnMeta || !cnMeta.counts) return [];
    const counts = cnMeta.counts;
    const order = Array.isArray(cnMeta.order) ? cnMeta.order : CN_MAIN_GROUPS;
    // 顺序：精选 → 央广/央视/国广/直辖市/港澳台（order 定义的固定组）→ 省份按台数降序 → 综合/网络垫底
    const fixed = order.filter(function (g) { return (counts[g] || 0) > 0 && g !== '综合' && g !== '网络'; });
    const provinces = Object.keys(counts).filter(function (g) {
      return (counts[g] || 0) > 0 && g !== '综合' && g !== '网络' && fixed.indexOf(g) < 0;
    }).sort(function (a, b) { return (counts[b] || 0) - (counts[a] || 0); });
    const tail = ['综合', '网络'].filter(function (g) { return (counts[g] || 0) > 0; });
    const groups = fixed.concat(provinces, tail);
    return groups.map(function (g) {
      const zh = g === '精选' ? i18n.t('cn.featured') : g;
      const iconSvg = (cnMeta.icons && cnMeta.icons[g])
        ? catIcon(cnMeta.icons[g])
        : '<svg width="18" height="18"><use href="#i-globe"/></svg>';
      return { action: 'cat', type: 'cn', key: g, name: zh, handle: true,
        num: countSub(counts[g]),
        iconSvg: iconSvg,
        data: { cnGroup: g } };
    });
  }

  function renderCnGroup() {
    const wrap = $('cn-group-wrap');
    if (!wrap) return;
    const cards = cnGroupCards();
    if (!cards.length) { wrap.hidden = true; return; }
    wrap.hidden = false;
    setHomeGroup('home-cn', renderCatGroup('cnradio', cards, function (c) { return c; }));
  }

  /* ---------- 手动添加 ---------- */
  function manualStationList() { return store.manual.list(); }

  function renderManualCards() {
    const list = manualStationList();
    let html = catCardHtml({
      action: 'manual-add', type: 'manual', key: '__add__', hue: 0, group: 'manual',
      name: i18n.t('manual.addCard'), sub: i18n.t('manual.emptySub'),
      iconSvg: '<svg width="18" height="18"><use href="#i-plus"/></svg>',
    });
    const mkeys = list.map(function (s) { return s.stationuuid; });
    const mhues = hueFor('manual', mkeys);
    const ordered = store.order.apply('manual', list, function (s) { return s.stationuuid; });
    html += ordered.map(function (s) {
      return catCardHtml({ group: 'manual',
        action: 'manual-play', type: 'manual', key: s.stationuuid, handle: true, hue: mhues[String(s.stationuuid)] || 0,
        name: s.name, sub: '', iconSvg: '<svg width="18" height="18"><use href="#i-music"/></svg>',
        data: { uuid: s.stationuuid },
      });
    }).join('');
    return html;
  }

  /* ---------- 首页卡片：拖拽手柄排序 + 长按删除 ---------- */
  const GROUP_BY_ID = {
    'home-quick': 'quick',
    'home-cn': 'cnradio',
    'home-decades': 'decades', 'home-countries': 'countries',
    'home-languages': 'languages', 'home-manual': 'manual',
  };
  DYNAMIC_GROUP_KEYS.forEach(function (k) { GROUP_BY_ID['home-' + k] = k; });

  function isReorderableCard(cardEl) {
    return !!(cardEl && cardEl.classList.contains('cat-card') && cardEl.classList.contains('reorderable'));
  }

  function saveGroupOrder(grid) {
    const group = GROUP_BY_ID[grid.id];
    if (!group) return;
    const keys = [];
    grid.querySelectorAll('.cat-card').forEach(function (c) {
      if (isReorderableCard(c)) keys.push(c.getAttribute('data-key'));
    });
    store.order.set(group, keys);
  }

  /* ---------- 首页卡片手势：整卡直接拖动排序 + 长按移除（自动收起） ---------- */
  // 移除叉显示后一段时间无操作自动收起；显示 / 二次确认时重置计时
  function armDelAutoHide() {
    if (cardDelTimer) clearTimeout(cardDelTimer);
    cardDelTimer = setTimeout(function () { hideAllDelete(); }, 4500);
  }
  function showCardDel(card) {
    hideAllDelete();
    card.classList.add('del-mode');
    armDelAutoHide();
  }
  // 吞掉下一次 click（拖拽/长按后浏览器仍会补发 click）
  function swallowNextClick() {
    suppressCardClick = true;
    if (cardClickTimer) clearTimeout(cardClickTimer);
    cardClickTimer = setTimeout(function () { suppressCardClick = false; }, 60);
  }

  /* 首页卡片拖动排序：SortableJS ghost 占位 + dnd-kit DragOverlay 跟手浮层 + closestCenter。
     把「跟手的卡片」与「参与排序的占位」拆成两个对象，换位不再瞬移；配色绑定 key 不乱变。 */
  function bindCardGestures() {
    const container = $('view-home');
    if (!container) return;
    const MOVE_TOL = 6, INTENT_MS = 120, DROP_MS = 230;
    let g = null;
    let dropCleanup = null;

    function clearTimers() {
      if (!g) return;
      if (g.intentTimer) { clearTimeout(g.intentTimer); g.intentTimer = null; }
      if (g.longTimer) { clearTimeout(g.longTimer); g.longTimer = null; }
    }
    function cleanup(card, grid, fl) {
      if (g && g.anim != null) { cancelAnimationFrame(g.anim); g.anim = null; }
      if (fl && fl.parentNode) fl.parentNode.removeChild(fl);
      if (card) card.classList.remove('is-ghost');
      if (grid) {
        grid.classList.remove('reordering');
        grid.querySelectorAll('.cat-card').forEach(function (c) {
          c.style.transition = ''; c.style.transform = ''; c.style.willChange = '';
        });
      }
      document.body.classList.remove('card-reordering');
    }
    // dnd-kit arrayMove：纯数组移动，返回新数组（拖动期间绝不碰 DOM 顺序）
    function arrayMove(arr, from, to) {
      const a = arr.slice();
      a.splice(to, 0, a.splice(from, 1)[0]);
      return a;
    }
    // 只测量可排序卡；非排序卡(如「手动添加」)固定不动，不参与几何/换位。
    function measure(grid) {
      const items = [];
      grid.querySelectorAll('.cat-card.reorderable').forEach(function (c) { items.push(c); });
      const rects = items.map(function (c) {
        const r = c.getBoundingClientRect();
        return { left: r.left, top: r.top, width: r.width, height: r.height,
                 cx: r.left + r.width / 2, cy: r.top + r.height / 2 };
      });
      return { items: items, rects: rects };
    }
    // dnd-kit rectSortingStrategy：newRects = arrayMove(rects, overIndex, activeIndex)，
    // 每个 index 的位移 = 新槽位矩形 - 原矩形。所有卡(含被拖的虚线洞)都用纯
    // translate3d 位移，DOM 顺序不动 —— 网格每个槽位始终恰好一张卡，不重叠、不留双洞。
    function setTransforms() {
      const rects = g.rects, ai = g.activeIndex, oi = g.overIndex;
      const newRects = arrayMove(rects, oi, ai);
      // 只更新目标，不直接写 style；由 stepTransforms 逐帧逼近，速度连续
      for (let i = 0; i < g.items.length; i++) {
        g.tgt[i] = [newRects[i].left - rects[i].left, newRects[i].top - rects[i].top];
      }
      if (g.anim == null) g.anim = requestAnimationFrame(stepTransforms);
    }
    function stepTransforms() {
      if (!g || !g.cur) return;
      // 临界阻尼弹簧：位置 cur + 速度 vel 双状态。一阶指数的速度跟误差成正比，
      // 目标一跳就瞬间拉满 -> 起步冲击(顿挫)。二阶系统让速度从 0 平滑加速再衰减成钟形。
      // 过阻尼参数（仿真定版）：k=0.20/d=0.55，76px 位移过冲仅 1.6px、约 18 帧落定；
      // 速度 8.4->12.0->12.7->11.7->... 是平滑钟形，不再有起步冲击与回弹。
      const K = 0.20, D = 0.55, VMAX = 12;
      let busy = false;
      for (let i = 0; i < g.items.length; i++) {
        const c = g.cur[i], v = g.vel[i], t = g.tgt[i];
        v[0] = (v[0] + (t[0] - c[0]) * K) * D;
        v[1] = (v[1] + (t[1] - c[1]) * K) * D;
        // 削掉大位移时的起步尖峰（速度上限，不改最终落点）
        if (v[0] > VMAX) v[0] = VMAX; else if (v[0] < -VMAX) v[0] = -VMAX;
        if (v[1] > VMAX) v[1] = VMAX; else if (v[1] < -VMAX) v[1] = -VMAX;
        c[0] += v[0]; c[1] += v[1];
        if (Math.abs(t[0] - c[0]) > 0.25 || Math.abs(t[1] - c[1]) > 0.25 ||
            Math.abs(v[0]) > 0.15 || Math.abs(v[1]) > 0.15) busy = true;
        else { c[0] = t[0]; c[1] = t[1]; v[0] = 0; v[1] = 0; }
        g.items[i].style.transform = 'translate3d(' + c[0].toFixed(1) + 'px,' + c[1].toFixed(1) + 'px,0)';
      }
      g.anim = busy ? requestAnimationFrame(stepTransforms) : null;
    }
    // 落点 = 指针最近的「初始槽位中心」。固定快照 + 单调映射，定位恒定、无 off-by-one。
    function updateOver(x, y) {
      const rects = g.rects;
      let best = 0, bd = Infinity;
      for (let i = 0; i < rects.length; i++) {
        const dx = x - rects[i].cx, dy = y - rects[i].cy;
        const d = dx * dx + dy * dy;
        if (d < bd) { bd = d; best = i; }
      }
      if (best === g.overIndex) return;
      g.overIndex = best;
      setTransforms();
    }
    function beginDrag() {
      if (!g || g.mode !== 'pending') return;
      if (g.longTimer) { clearTimeout(g.longTimer); g.longTimer = null; }
      const card = g.card, grid = g.grid;
      const m = measure(grid);
      if (m.items.length < 2 || m.items.indexOf(card) < 0) { g = null; return; }
      g.items = m.items; g.rects = m.rects;
      g.activeIndex = m.items.indexOf(card);
      g.overIndex = g.activeIndex;
      const r0 = m.rects[g.activeIndex];
      // 所有卡(含被拖的洞)统一挂 transform 过渡：之后每帧只改 transform 目标值，
      // 浏览器在合成层插值，不再有 "transition:none -> 强制 reflow -> rAF" 的逐帧闪断。
      // rAF 指数弹簧：当前位移与目标位移分开保存；目标阶跃时不重置当前值，
      // 速度 = (目标-当前)*k 连续变化，不再有 CSS transition 每次重新起步的顿感。
      g.cur = m.items.map(function () { return [0, 0]; });
      g.tgt = m.items.map(function () { return [0, 0]; });
      g.vel = m.items.map(function () { return [0, 0]; });
      g.anim = null;
      m.items.forEach(function (c) {
        c.style.willChange = 'transform';
        c.style.transition = 'none';
        c.style.transform = 'translate3d(0px,0px,0px)';
      });
      const fl = card.cloneNode(true);
      // cloneNode 会复制 card 刚被设上的内联 transition(transform .24s)，
      // 内联优先级高于 .drag-float 的 transition:none，浮层会每帧插值 transform
      // 导致跟手滞后(~17px)。此处显式重置为不含 transform 的过渡。
      fl.style.transition = 'box-shadow .16s ease, opacity .16s ease';
      fl.classList.add('drag-float', 'dragging');
      fl.classList.remove('del-mode', 'armed', 'is-ghost');
      fl.removeAttribute('data-action');
      fl.setAttribute('aria-hidden', 'true');
      fl.style.left = r0.left + 'px';
      fl.style.top = r0.top + 'px';
      fl.style.width = r0.width + 'px';
      fl.style.height = r0.height + 'px';
      fl.style.transform = 'translate3d(0,0,0) scale(1.02)';
      document.body.appendChild(fl);
      card.classList.add('is-ghost');
      grid.classList.add('reordering');
      document.body.classList.add('card-reordering');
      g.floatNode = fl;
      g.mode = 'drag';
      requestAnimationFrame(function () {
        if (g && g.floatNode === fl && g.mode === 'drag') fl.classList.add('lifted');
      });
    }
    // 只在松手时提交一次：按 arrayMove 得到最终顺序，重排 DOM 一次、持久化一次。
    // 拖动全程 DOM 顺序不变 => 中途零 reflow / 零闪屏。
    function commitOrder() {
      if (g.anim != null) { cancelAnimationFrame(g.anim); g.anim = null; }
      g.cur = null; g.tgt = null; g.vel = null;
      const from = g.activeIndex, to = g.overIndex;
      const ordered = arrayMove(g.items, from, to);
      const grid = g.grid;
      g.items.forEach(function (c) {
        c.style.transition = 'none'; c.style.transform = ''; c.style.willChange = '';
      });
      // 找「最后一个可排序卡之后的兄弟」当固定锚点(非可排序卡或 null)，
      // 依次 insertBefore 插到它前面即可保序；锚点不属于 ordered，不会自插入。
      const set = {}; g.items.forEach(function (c) { set[c.getAttribute('data-key')] = 1; });
      const kids = [].slice.call(grid.children);
      let ref = null;
      for (let i = kids.length - 1; i >= 0; i--) {
        const k = kids[i].getAttribute && kids[i].getAttribute('data-key');
        if (k && set[k]) { ref = kids[i].nextSibling; break; }
      }
      ordered.forEach(function (c) { grid.insertBefore(c, ref); });
      const keys = ordered.map(function (c) { return c.getAttribute('data-key'); });
      const group = GROUP_BY_ID[grid.id];
      if (group) store.order.set(group, keys);
    }
    function finish() {
      if (!g) return;
      if (g.mode !== 'drag') { clearTimers(); g = null; return; }
      clearTimers();
      const card = g.card, grid = g.grid, fl = g.floatNode;
      const flRect = fl ? fl.getBoundingClientRect() : null;
      commitOrder();                                 // 一次性重排 DOM
      const dest = card.getBoundingClientRect();     // 被拖卡提交后的真实落点
      swallowNextClick();
      if (fl && flRect) {
        // 落位动画：浮层从当前手指位置平滑飞到它最终槽位，全程 transform(GPU)，
        // 不再动 left/top；到位后移除浮层、露出真实卡片。
        const dx = dest.left - flRect.left, dy = dest.top - flRect.top;
        // 缓入缓出：原曲线起步过猛，与让位弹簧的钟形速度衔接不上
        fl.style.transition = 'transform ' + DROP_MS + 'ms cubic-bezier(.4,0,.2,1),' +
                              'box-shadow ' + DROP_MS + 'ms ease, opacity ' + DROP_MS + 'ms ease';
        fl.style.transform = 'translate3d(' + dx.toFixed(1) + 'px,' + dy.toFixed(1) + 'px,0) scale(0.943)';
        fl.style.boxShadow = '0 2px 10px rgba(0,0,0,0.2)';
        fl.style.opacity = '0.98';
      }
      dropCleanup = function () { cleanup(card, grid, fl); dropCleanup = null; };
      setTimeout(function () { if (dropCleanup) dropCleanup(); }, DROP_MS + 20);
      g = null;
    }
    function down(e) {
      const card = e.target.closest('.cat-card');
      if (!card || !isReorderableCard(card)) return;
      if (e.target.closest('.cc-del') || e.target.closest('.cc-black')) return;
      const grid = card.closest('.cat-grid');
      if (!grid || !GROUP_BY_ID[grid.id]) return;
      if (dropCleanup) dropCleanup();
      if (g) { clearTimers(); g = null; }
      try { card.setPointerCapture(e.pointerId); } catch (err) {}
      const isMouse = e.pointerType === 'mouse';
      g = { card: card, grid: grid, x: e.clientX, y: e.clientY,
            pointerId: e.pointerId, isMouse: isMouse, mode: 'pending',
            items: null, rects: null, activeIndex: -1, overIndex: -1,
            floatNode: null, intentReady: isMouse, moved: false,
            cur: null, tgt: null, vel: null, anim: null,
            intentTimer: null, longTimer: null };
      if (!isMouse) {
        g.intentTimer = setTimeout(function () {
          if (g && g.mode === 'pending') g.intentReady = true;
        }, INTENT_MS);
      }
      const captured = g;
      g.longTimer = setTimeout(function () {
        if (g === captured && g.mode === 'pending' && !g.moved) {
          showCardDel(card);
          delJustShown = Date.now();
          clearTimers();
          g = null;
        }
      }, 550);
    }
    function move(e) {
      if (!g) return;
      if (g.pointerId != null && e.pointerId !== g.pointerId) return;
      const dx = e.clientX - g.x, dy = e.clientY - g.y;
      const dist = Math.max(Math.abs(dx), Math.abs(dy));
      if (g.mode === 'pending') {
        if (dist > MOVE_TOL) {
          g.moved = true;
          if (g.longTimer) { clearTimeout(g.longTimer); g.longTimer = null; }
          if (g.intentReady) beginDrag();
          else if (dist > 12) { clearTimers(); g = null; return; }
          else return;
        } else return;
      }
      if (g.mode !== 'drag') return;
      if (e.cancelable) e.preventDefault();
      // 跟手浮层：只改 transform: translate3d（合成层/GPU），不动 left/top => 不触发
      // 逐帧 layout；锚点恒定是初始槽位，定位不受任何 DOM 变化影响。
      if (g.floatNode) {
        g.floatNode.style.transform = 'translate3d(' + dx.toFixed(1) + 'px,' + dy.toFixed(1) + 'px,0) scale(1.06) rotate(-0.6deg)';
      }
      if (dist > 8) updateOver(e.clientX, e.clientY);
    }
    function up(e) {
      if (!g) return;
      if (g.pointerId != null && e.pointerId != null && e.pointerId !== g.pointerId) return;
      finish();
    }
    container.addEventListener('pointerdown', down);
    container.addEventListener('pointermove', move);
    container.addEventListener('pointerup', up);
    container.addEventListener('pointercancel', up);
    window.addEventListener('blur', function () {
      if (dropCleanup) dropCleanup();
      if (g) { cleanup(g.card, g.grid, g.floatNode); clearTimers(); g = null; }
    });
    document.addEventListener('touchmove', function (e) {
      if (g && g.mode === 'drag' && e.cancelable) e.preventDefault();
    }, { passive: false });
    container.addEventListener('contextmenu', function (e) {
      if (e.target.closest('.cat-card')) e.preventDefault();
    });
    document.addEventListener('pointerdown', function (e) {
      if (e.target.closest && e.target.closest('.cc-del, .cc-black')) return;
      if (Date.now() - delJustShown < 400) return;
      if (document.querySelector('.cat-card.del-mode, .cat-card.armed')) hideAllDelete();
    }, true);
  }
  function hideAllDelete() {
    if (cardDelTimer) { clearTimeout(cardDelTimer); cardDelTimer = null; }
    document.querySelectorAll('.cat-card.del-mode, .cat-card.armed').forEach(function (c) {
      c.classList.remove('del-mode', 'armed');
    });
  }

  function doDeleteCard(card) {
    const grid = card.closest('.cat-grid');
    const group = grid ? GROUP_BY_ID[grid.id] : '';
    const key = card.getAttribute('data-key');
    hideAllDelete();
    if (group === 'manual') {
      store.manual.remove(key);   // 手动电台：真正删除
    } else if (group) {
      store.hiddenCats.add(group, key);   // 目录分类：隐藏
    }
    renderHome();
    renderSettings();
  }

  /* ---------- Category（分类详情） ---------- */
  let currentCategory = null;   // {type, key, label, title}

  function openCategory(type, key, title) {
    currentCategory = { type: type, key: key, title: title || catLabel(key, key) };
    switchView('category');
    renderCategory();
  }

  function renderCategory() {
    const list = $('category-list');
    if (!list || !currentCategory) return;
    list.innerHTML = skeletonHtml(5);

    let req;
    if (currentCategory.type === 'hot') {
      req = api.hot(200);
    } else if (currentCategory.type === 'cn') {
      // 中国电台组：走 /gr-cn（后端聚合社区合集），最多 300 条
      req = api.cnStations(currentCategory.key, 300);
      req.then(function (arr) {
        const items = filterBlacklisted(arr || []);
        if (!items.length) {
          list.innerHTML = emptyHtml(i18n.t('cat.empty'), i18n.t('cn.loadingHint'));
        } else {
          list.innerHTML = items.map(function (s) { return stationHtml(s); }).join('');
        }
        refreshConnDots();
      }).catch(function () {
        list.innerHTML = emptyHtml(i18n.t('player.error'), '');
      });
      return;
    } else {
      const params = { order: 'votes', reverse: true, limit: 200 };
      if (currentCategory.type === 'country') params.countrycode = currentCategory.key;
      else if (currentCategory.type === 'language') params.language = currentCategory.key;
      else params.tag = currentCategory.key; // genre / decade
      req = api.search(params);
    }

    req.then(function (arr) {
      const items = filterBlacklisted(arr);
      if (!items.length) {
        list.innerHTML = emptyHtml(i18n.t('cat.empty'), '');
      } else {
        list.innerHTML = items.map(function (s) { return stationHtml(s); }).join('');
      }
      refreshConnDots();
    }).catch(function () {
      list.innerHTML = emptyHtml(i18n.t('player.error'), '');
    });
  }

  /* ---------- Search ---------- */
  async function loadCountriesAndTags() {
    try { countries = (await api.countries()) || []; } catch (e) { countries = []; }
    try {
      const raw = (await api.tags()) || [];
      // 取 stationcount 前 16 的标签作为快捷 chips
      tags = raw.filter(function (t) { return t.stationcount > 100; }).slice(0, 24);
    } catch (e) { tags = []; }
    renderSearchChips();
  }

  function renderSearchChips() {
    // 国家 chips
    const countryList = countries.slice(0, 30);
    let cHtml = '<button class="chip' + (searchCountry === '' ? ' active' : '') + '" data-action="country" data-code="">' + i18n.t('search.all') + '</button>';
    countryList.forEach(function (c) {
      const code = c.iso_3166_1 || '';
      cHtml += '<button class="chip' + (searchCountry === code ? ' active' : '') + '" data-action="country" data-code="' + esc(code) + '">' + esc(c.name) + '</button>';
    });
    $('search-country-chips').innerHTML = cHtml;

    // 标签 chips（当前筛选标签不在热门列表时也补一个，保证可见可取消）
    let tHtml = '<button class="chip' + (searchTag === '' ? ' active' : '') + '" data-action="tag" data-tag="">' + i18n.t('search.allTags') + '</button>';
    const inList = searchTag && tags.some(function (tg) { return tg.name === searchTag; });
    if (searchTag && !inList) {
      const sKey = 'tag.' + searchTag;
      const sLabel = i18n.t(sKey);
      tHtml += '<button class="chip active" data-action="tag" data-tag="' + esc(searchTag) + '">' +
        esc(sLabel === sKey ? searchTag : sLabel) + '</button>';
    }
    tags.forEach(function (tg) {
      const name = tg.name;
      const tKey = 'tag.' + name;
      const label = i18n.t(tKey);
      const display = label === tKey ? name : label; // 无译名回落标签原名
      tHtml += '<button class="chip' + (searchTag === name ? ' active' : '') + '" data-action="tag" data-tag="' + esc(name) + '">' + esc(display) + '</button>';
    });
    $('search-tag-chips').innerHTML = tHtml;
  }

  // 输入时：按关键字匹配预选标签/国家，展示在搜索框下方作为补齐建议（点击即采用）
  function renderSuggest(kw) {
    const box = $('search-suggest');
    if (!box) return;
    kw = String(kw || '').trim().toLowerCase();
    if (!kw) { box.hidden = true; box.innerHTML = ''; return; }
    const hits = [];
    // 匹配标签（最多 6 个）
    tags.forEach(function (tg) {
      if (hits.length >= 6) return;
      const name = tg.name || '';
      const tKey = 'tag.' + name;
      const label = i18n.t(tKey);
      const disp = label === tKey ? name : label;
      if (name.toLowerCase().indexOf(kw) >= 0 || disp.toLowerCase().indexOf(kw) >= 0) {
        if (!hits.some(function (h) { return h.type === 'tag' && h.value === name; })) {
          hits.push({ type: 'tag', value: name, label: disp, icon: '#i-music' });
        }
      }
    });
    // 匹配国家（最多 4 个）
    countries.forEach(function (ct) {
      if (hits.length >= 10) return;
      const name = ct.name || '';
      if (name.toLowerCase().indexOf(kw) >= 0) {
        if (!hits.some(function (h) { return h.type === 'country' && h.value === (ct.iso_3166_1 || ''); })) {
          hits.push({ type: 'country', value: ct.iso_3166_1 || '', label: name, icon: '#i-globe' });
        }
      }
    });
    if (!hits.length) { box.hidden = true; box.innerHTML = ''; return; }
    box.hidden = false;
    let html = '<div class="suggest-label">' + esc(i18n.t('search.suggestLabel')) + '</div><div class="suggest-chips">';
    hits.forEach(function (h) {
      html += '<button class="suggest-chip" data-action="suggest" data-stype="' + h.type + '" data-svalue="' + esc(h.value) + '">' +
        '<svg width="13" height="13"><use href="' + h.icon + '"/></svg>' + esc(h.label) + '</button>';
    });
    html += '</div>';
    box.innerHTML = html;
  }

  function doSearch() {
    const kw = $('search-input').value.trim();
    renderSuggest(kw);
    const list = $('search-result-list');
    list.innerHTML = skeletonHtml(5);

    const params = { order: 'clickcount', reverse: true };
    if (kw) params.name = kw;
    if (searchCountry) params.countrycode = searchCountry;
    if (searchTag) params.tag = searchTag;

    api.search(params).then(function (result) {
      const arr = filterBlacklisted(result);
      if (!arr.length) {
        list.innerHTML = emptyHtml(i18n.t('search.noResult'), i18n.t('search.tryOther'));
      } else {
        list.innerHTML = arr.map(function (s) { return stationHtml(s); }).join('');
      }
      refreshConnDots();
      const noFilter = !kw && !searchCountry && !searchTag;
      $('search-result-title').textContent = noFilter
        ? i18n.t('home.hot') + ' · ' + arr.length + i18n.t('search.resultCount')
        : i18n.t('search.result') + ' · ' + arr.length + i18n.t('search.resultCount');
    }).catch(function () {
      list.innerHTML = emptyHtml(i18n.t('player.error'), i18n.t('search.tryOther'));
    });
  }

  /* ---------- 偏好（收藏 + 黑名单） ---------- */
  function renderPreferences() {
    // 收藏
    const favList = store.favorites.list();
    const favEl = $('favorites-list');
    if (!favList.length) {
      favEl.innerHTML = emptyHtml(i18n.t('favorites.empty'), i18n.t('favorites.emptySub'));
    } else {
      favEl.innerHTML = favList.map(function (s) {
        stationsCache[s.stationuuid] = s;
        return '<div class="station" data-uuid="' + esc(s.stationuuid) + '">' +
          '<div class="cover">' + coverHtml(s) + '</div>' +
          '<div class="meta"><div class="name">' + esc(s.name) + connDotHtml() + '</div>' +
          '<div class="info">' + esc(stationInfo(s)) + '</div></div>' +
          '<button class="play" data-action="play" aria-label="播放"><svg width="28" height="28"><use href="#i-play"/></svg></button>' +
          '<button class="play ghost" data-action="unfav" aria-label="取消收藏" style="color:var(--red)"><svg width="24" height="24"><use href="#i-heart-fill"/></svg></button>' +
        '</div>';
      }).join('');
    }
    // 收藏标签卡片
    const cfl = $('catfav-list');
    const catFavList = store.catFav.list();
    cfl.innerHTML = catFavList.length
      ? catFavList.map(favCatCardHtml).join('')
      : emptyHtml(i18n.t('catfav.empty'), i18n.t('catfav.emptySub'));
    // 标签卡片黑名单
    const cbl = $('catblack-list');
    const catBlackList = store.catBlack.list();
    cbl.innerHTML = catBlackList.length
      ? catBlackList.map(blackCatCardHtml).join('')
      : emptyHtml(i18n.t('catblack.empty'), i18n.t('catblack.emptySub'));
    // 黑名单
    const blList = store.blacklist.list();
    const blEl = $('blacklist-list');
    if (!blList.length) {
      blEl.innerHTML = emptyHtml(i18n.t('blacklist.empty'), i18n.t('blacklist.emptySub'));
    } else {
      blEl.innerHTML = blList.map(function (s) {
        stationsCache[s.stationuuid] = s;
        return '<div class="station" data-uuid="' + esc(s.stationuuid) + '">' +
          '<div class="cover">' + coverHtml(s) + '</div>' +
          '<div class="meta"><div class="name">' + esc(s.name) + '</div>' +
          '<div class="info">' + esc(stationInfo(s)) + '</div></div>' +
          '<button class="play ghost" data-action="unblack" aria-label="移出黑名单" style="color:var(--label-2)"><svg width="16" height="16"><use href="#i-ban"/></svg></button>' +
        '</div>';
      }).join('');
    }
    refreshConnDots();
    applyStaticFoldState();
  }

  /* ---------- History ---------- */
  function renderHistory() {
    const list = filterBlacklisted(store.history.list().map(function (h) { return h.station; }));
    const el = $('history-list');
    if (!list.length) {
      el.innerHTML = emptyHtml(i18n.t('history.empty'), i18n.t('history.emptySub'));
      return;
    }
    let html = list.map(function (s) {
      return stationHtml(s);
    }).join('');
    html += '<div class="station" style="justify-content:center;color:var(--red)"><button data-action="clear-history" style="color:var(--red);font-weight:500">' + i18n.t('history.clear') + '</button></div>';
    el.innerHTML = html;
    refreshConnDots();
  }

  /* ---------- Settings ---------- */
  let appVersion = '—';        // 由 /gr-status 返回的 version 覆盖（后端读 TRIM_APPVER，权威）

  function kvRow(k, v, dot, cls) {
    const dotHtml = dot ? '<span class="dot ' + esc(dot) + '"></span>' : '';
    return '<div class="kv-row"><div class="k">' + dotHtml +
      '<span class="txt">' + esc(k) + '</span></div>' +
      '<div class="v">' + esc(v) + '</div></div>';
  }
  // 状态圆点放在 value（已同步/运行中）前面，不再是 label 前缀
  function kvRowDot(k, v, dot) {
    const dotHtml = '<span class="dot ' + esc(dot) + '"></span>';
    return '<div class="kv-row"><div class="k">' +
      '<span class="txt">' + esc(k) + '</span></div>' +
      '<div class="v">' + dotHtml + esc(v) + '</div></div>';
  }

  function relayUpstreamLabel(relay) {
    if (!relay) return i18n.t('relay.upstream.none');
    if (relay.chain === 'fnmusic-ext') return i18n.t('relay.upstream.ext');
    if (relay.upstream === 'official') return i18n.t('relay.upstream.official');
    return i18n.t('relay.upstream.none');
  }

  function renderStatusData(data) {
    const stats = $('settings-stats');
    if (!data) {
      stats.innerHTML = '<div class="kv-row"><div class="k"><span class="dot off"></span>' +
        '<span class="txt">' + i18n.t('stats.unavailable') + '</span></div></div>';
    } else {
      if (data.version) appVersion = data.version;
      const aboutInfo = document.querySelector('#settings-about .info');
      if (aboutInfo) aboutInfo.textContent = i18n.t('settings.about.version') + ' ' + appVersion;
      const s = data;
      const fmt = function (n) { return (n || 0).toLocaleString(); };
      // 电台总数 = 库内全量（radio-browser）+ 中国电台社区合集；下面四行是抽样池的连通性分布。
      const libTotal = s.libTotal || 0;
      const cnTotal = s.cnTotal || 0;
      const totalAll = s.totalAll || (libTotal + cnTotal);
      let html =
        kvRow(i18n.t('stats.total'), fmt(totalAll), 'total') +
        kvRow(i18n.t('stats.totalLib'), fmt(libTotal), 'total') +
        kvRow(i18n.t('stats.totalCN'), fmt(cnTotal), 'total') +
        kvRow(i18n.t('stats.sampled'), fmt(s.total), 'sampled') +
        kvRow(i18n.t('stats.reachable'), fmt(s.reachable), 'ok') +
        kvRow(i18n.t('stats.unstable'), fmt(s.unstable), 'unstable') +
        kvRow(i18n.t('stats.unreachable'), fmt(s.unreachable), 'fail') +
        kvRow(i18n.t('stats.pending'), fmt(s.pending), 'pending');
      if (!s.warmed) {
        html += '<div class="kv-row"><div class="k">' +
          '<span class="txt" style="color:var(--label-3);font-size:12px">' + i18n.t('stats.warming') + '</span></div></div>';
      }
      html += '<div class="stat-actions">' +
        '<button class="stat-btn" id="conn-refresh"><svg width="15" height="15"><use href="#i-refresh"/></svg><span>' + esc(i18n.t('stats.refresh')) + '</span></button>' +
        '<div class="stat-auto"><span>' + esc(i18n.t('stats.auto')) + '</span>' +
        '<button class="switch small' + (s.connAuto !== false ? ' on' : '') + '" id="conn-auto" role="switch" aria-checked="' + (s.connAuto !== false ? 'true' : 'false') + '" aria-label="' + esc(i18n.t('stats.auto')) + '"><span class="knob"></span></button></div>' +
        '</div>';
      stats.innerHTML = html;
    }
    const relay = $('settings-relay');
    const r = data && data.relay;
    const running = !!(r && (r.mode === 'taken' || r.mode === 'chained'));
    const enabled = !r || r.enabled !== false;
    relayEnabled = enabled;
    const modeKey = r && r.mode === 'chained' ? 'relay.mode.chained'
      : r && r.mode === 'taken' ? 'relay.mode.taken' : 'relay.mode.standalone';
    relay.innerHTML =
      '<div class="proxy-top" style="padding:12px 14px">' +
        '<div class="proxy-desc">' + esc(i18n.t('relay.switch.desc')) + '</div>' +
        '<button class="switch' + (enabled ? ' on' : '') + '" id="relay-switch" role="switch" aria-checked="' + (enabled ? 'true' : 'false') + '" aria-label="' + esc(i18n.t('relay.switch')) + '"><span class="knob"></span></button>' +
      '</div>' +
      kvRowDot(i18n.t('relay.switch'), enabled ? i18n.t('relay.synced') : i18n.t('relay.notsynced'), enabled ? 'live' : 'off') +
      kvRowDot(i18n.t('relay.status'),
        running ? i18n.t('relay.status.running') : i18n.t('relay.status.off'),
        running ? 'live' : 'off') +
      kvRow(i18n.t('relay.mode'), i18n.t(modeKey)) +
      kvRow(i18n.t('relay.upstream'), relayUpstreamLabel(r));
  }

  function renderSettings() {
    $('settings-stats').innerHTML = '<div class="kv-row"><div class="k">' +
      '<span class="txt" style="color:var(--label-3)">' + i18n.t('stats.warming') + '</span></div></div>';
    $('settings-relay').innerHTML = '';
    api.status().then(renderStatusData);
    renderStationsCard();

    const favN = store.favorites.list().length;
    const blN = store.blacklist.list().length;
    const histN = store.history.list().length;
    const hiddenN = Object.keys(store.hiddenCats.list()).length;
    const catFavN = store.catFav.list().length;
    const catBlackN = store.catBlack.list().length;
    let dataHtml =
      kvRow(i18n.t('data.favCount'), String(favN)) +
      kvRow(i18n.t('prefs.catfav'), String(catFavN)) +
      kvRow(i18n.t('prefs.blacklist'), String(blN)) +
      kvRow(i18n.t('prefs.catblack'), String(catBlackN)) +
      kvRow(i18n.t('data.histCount'), String(histN));
    if (hiddenN > 0) {
      dataHtml += '<div class="kv-row action" data-action="restore-hidden" role="button">' +
        '<div class="k"><span class="txt">' + i18n.t('home.restoreHidden') + '</span></div>' +
        '<div class="v">' + String(hiddenN) + '</div></div>';
    }
    dataHtml += '<div class="kv-row action" data-action="clear-history" role="button">' +
      '<div class="k"><span class="txt">' + i18n.t('data.clearHistory') + '</span></div></div>';
    $('settings-data').innerHTML = dataHtml;

    renderProxyCard();
    api.proxyGet().then(applyProxyState);

    $('settings-about').innerHTML =
      '<div class="station"><div class="meta">' +
      '<div class="name">' + esc(i18n.t('settings.about.desc')) + '</div>' +
      '<div class="info">' + esc(i18n.t('settings.about.version')) + ' ' + esc(appVersion) + '</div>' +
      '</div></div>' +
      '<div class="kv-row action about-row" data-action="check-update" role="button">' +
      '<div class="k"><svg width="18" height="18"><use href="#i-refresh"/></svg><span class="txt">' + esc(i18n.t('about.checkUpdate')) + '</span></div>' +
      '<div class="v"><svg class="chev" width="16" height="16"><use href="#i-back"/></svg></div></div>' +
      '<div id="check-update-status" class="check-update-status" aria-live="polite"></div>' +
      '<div class="kv-row action about-row" data-action="guide-open" role="button">' +
      '<div class="k"><svg width="18" height="18"><use href="#i-list"/></svg><span class="txt">' + esc(i18n.t('about.guide')) + '</span></div>' +
      '<div class="v"><svg class="chev" width="16" height="16"><use href="#i-back"/></svg></div></div>';
  }

  /* ---------- 使用说明页 + 检查更新 ---------- */
  function guideSec(title, bodyHtml) {
    return '<div class="guide-sec"><div class="guide-sec-title">' + esc(title) + '</div>' + bodyHtml + '</div>';
  }
  function renderGuide() {
    const box = $('guide-body');
    if (!box) return;
    const body =
      guideSec(i18n.t('guide.intro.title'), '<div class="guide-p">' + esc(i18n.t('guide.intro.desc')) + '</div>') +
      guideSec(i18n.t('guide.gestures.title'), '<div class="guide-p">' + esc(i18n.t('guide.gestures.swipe')) + '</div>' +
        '<div class="guide-p">' + esc(i18n.t('guide.gestures.tap')) + '</div>') +
      guideSec(i18n.t('guide.cards.title'), '<div class="guide-p">' + esc(i18n.t('guide.cards.desc')) + '</div>') +
      guideSec(i18n.t('guide.sources.title'), '<div class="guide-p">' + esc(i18n.t('guide.sources.desc')) + '</div>') +
      '<div class="guide-p guide-foot">' + esc(i18n.t('guide.foot')) + '</div>';
    box.innerHTML = body;
  }

  function aboutMsg(text, ok) {
    const el = $('about-msg');
    if (!el) return;
    el.textContent = text || '';
    el.classList.toggle('ok', !!ok);
    el.classList.toggle('err', !!text && !ok);
  }
  function renderChangelog(v) {
    const list = $('ver-list');
    if (!list) return;
    const lines = (v && v.changelog ? String(v.changelog) : '').split(/\n+/).filter(Boolean);
    if (!lines.length) { list.innerHTML = '<div class="ver-line">—</div>'; return; }
    list.innerHTML = lines.map(function (line) { return '<div class="ver-line">' + esc(line) + '</div>'; }).join('');
  }
  function verStatus(text, kind) {
    const el = $('ver-status');
    if (!el) return;
    el.textContent = text || '';
    el.className = 'ver-status' + (kind ? ' ' + kind : '');
  }
  function checkUpdateStatus(text, kind) {
    const el = $('check-update-status');
    if (!el) return;
    el.textContent = text || '';
    el.className = 'check-update-status' + (kind ? ' ' + kind : '');
  }
  function checkUpdate() {
    checkUpdateStatus(i18n.t('about.checking'), '');
    api.version().then(function (v) {
      if (!v || !v.version) { checkUpdateStatus(i18n.t('about.checkFail'), 'err'); return; }
      const remote = String(v.version).replace(/^v/, '');
      const local = String(appVersion || '').replace(/^v/, '');
      const newer = local && local !== '—' && cmpVer(remote, local) > 0;
      if (newer) checkUpdateStatus(i18n.t('about.hasUpdate') + ' ' + remote, 'warn');
      else if (local && local !== '—') checkUpdateStatus(i18n.t('about.latest') + ' (' + local + ')', 'ok');
      else checkUpdateStatus(i18n.t('about.currentVer') + ' ' + remote, 'ok');
    }).catch(function () { checkUpdateStatus(i18n.t('about.checkFail'), 'err'); });
  }
  function openVerSheet() {
    const sh = $('ver-sheet');
    if (!sh) return;
    sh.classList.add('open'); sh.setAttribute('aria-hidden', 'false'); syncBodyLock();
  }
  function closeVerSheet() {
    const sh = $('ver-sheet');
    if (!sh) return;
    sh.classList.remove('open'); sh.setAttribute('aria-hidden', 'true'); syncBodyLock();
  }
  function cmpVer(a, b) {
    const pa = String(a).split(/[.\-]/), pb = String(b).split(/[.\-]/);
    for (let i = 0; i < Math.max(pa.length, pb.length); i++) {
      const x = parseInt(pa[i], 10) || 0, y = parseInt(pb[i], 10) || 0;
      if (x !== y) return x > y ? 1 : -1;
    }
    return 0;
  }

  /* ---------- 电台管理（手动添加 + 数据源 合并折叠卡） ---------- */
  const SRC_LS_KEY = 'gr.sources-removed.v1';
  const STATIONS_OPEN_KEY = 'gr.stations-open.v1';
  function removedSources() {
    try { const a = JSON.parse(localStorage.getItem(SRC_LS_KEY) || '[]'); return Array.isArray(a) ? a : []; }
    catch (e) { return []; }
  }
  function saveRemovedSources(list) {
    try { localStorage.setItem(SRC_LS_KEY, JSON.stringify(list)); } catch (e) {}
  }
  function stationsCardOpen() {
    try { return localStorage.getItem(STATIONS_OPEN_KEY) !== '0'; } catch (e) { return true; }
  }
  function setStationsCardOpen(open) {
    try { localStorage.setItem(STATIONS_OPEN_KEY, open ? '1' : '0'); } catch (e) {}
  }

  function renderStationsCard() {
    const el = $('settings-stations');
    if (!el) return;
    const open = stationsCardOpen();
    let html = '<button class="fold-head" id="stations-fold" aria-expanded="' + (open ? 'true' : 'false') + '">' +
      '<span class="fold-title">' + esc(i18n.t('settings.stations')) + '</span>' +
      '<span class="fold-chev' + (open ? ' up' : '') + '"></span></button>';
    if (open) {
      // 顺序：先「电台数据源」，再「手动添加电台」
      html += '<div class="fold-section"><div class="sub-title">' + esc(i18n.t('settings.sources')) + '</div>' +
        '<div class="manual-desc">' + esc(i18n.t('settings.sources.desc')) + '</div>' +
        '<div class="sources-list"><div class="kv-row"><div class="k"><span class="txt">…</span></div></div></div>' +
        '<div class="sources-actions"><button class="stat-btn" id="sources-restore"><svg width="15" height="15"><use href="#i-refresh"/></svg><span>' + esc(i18n.t('sources.restore')) + '</span></button></div>' +
        '</div>';
      html += '<div class="fold-section"><div class="sub-title">' + esc(i18n.t('settings.manual')) + '</div>';
      const list = manualStationList();
      html += '<div class="manual-desc">' + esc(i18n.t('settings.manual.desc')) + '</div>' +
        '<div class="manual-form">' +
          '<div class="manual-fields">' +
            '<input type="text" id="manual-name" class="manual-input" placeholder="' + esc(i18n.t('manual.namePh')) + '" autocomplete="off" />' +
            '<input type="text" id="manual-url" class="manual-input" placeholder="' + esc(i18n.t('manual.urlPh')) + '" spellcheck="false" autocomplete="off" />' +
          '</div>' +
          '<button class="manual-add-btn" id="manual-add-btn">' + esc(i18n.t('manual.addBtn')) + '</button>' +
        '</div>' +
        '<div class="manual-msg" id="manual-msg"></div>';
      if (list.length) {
        html += list.map(function (s) {
          return '<div class="manual-item">' +
            '<div class="mi-meta"><div class="mi-name">' + esc(s.name) + '</div>' +
            '<div class="mi-url">' + esc(s.url) + '</div></div>' +
            '<button class="mi-del" data-action="manual-del" data-uuid="' + esc(s.stationuuid) + '">' + esc(i18n.t('manual.delete')) + '</button>' +
          '</div>';
        }).join('');
      }
      html += '</div>';
    }
    el.innerHTML = html;

    $('stations-fold').addEventListener('click', function () {
      setStationsCardOpen(!stationsCardOpen());
      renderStationsCard();
    });
    if (!open) return;

    const btn = $('manual-add-btn');
    if (btn) btn.addEventListener('click', function () {
      const name = ($('manual-name').value || '').trim();
      const url = ($('manual-url').value || '').trim();
      const msg = $('manual-msg');
      const fail = function (key) { msg.textContent = i18n.t(key); msg.className = 'manual-msg err'; };
      if (!name) { fail('manual.invalidName'); return; }
      if (!/^https?:\/\/.+/i.test(url)) { fail('manual.invalidUrl'); return; }
      if (!store.manual.add(store.manual.make(name, url))) { fail('manual.duplicate'); return; }
      msg.textContent = i18n.t('manual.added');
      msg.className = 'manual-msg ok';
      renderStationsCard();
      renderHome();
    });
    const restore = $('sources-restore');
    if (restore) restore.addEventListener('click', function () {
      saveRemovedSources([]);
      renderSources();
      flashSourcesMsg(i18n.t('sources.restored'));
    });
    renderSources();
  }

  function flashSourcesMsg(text) {
    const box = $('settings-stations');
    if (!box) return;
    const sec = box.querySelector('.fold-section:first-child');
    if (!sec) return;
    let msg = sec.querySelector('.sources-msg');
    if (!msg) { msg = document.createElement('div'); msg.className = 'sources-msg'; sec.appendChild(msg); }
    msg.textContent = text;
    clearTimeout(msg._t);
    msg._t = setTimeout(function () { if (msg) msg.textContent = ''; }, 2500);
  }

  function renderSources() {
    const box = $('settings-stations');
    if (!box) return;
    const removed = removedSources();
    api.sources().then(function (res) {
      const box2 = $('settings-stations');
      if (!box2) return;
      const target = box2.querySelector('.sources-list');
      if (!target) return;
      const list = res && Array.isArray(res.sources) ? res.sources : [];
      const cnList = res && Array.isArray(res.cnSources) ? res.cnSources : [];
      const origin = (res && res.origin) ? res.origin : '';
      const srcDesc = $('settings-stations').querySelector('.sources-list');
      if (origin && srcDesc) {
        const key = 'sources.origin.' + (origin === 'remote' ? 'remote' : origin === 'cache' ? 'cache' : 'default');
        const badge = document.createElement('div');
        badge.className = 'sources-origin';
        badge.textContent = i18n.t(key);
        srcDesc.parentNode.insertBefore(badge, srcDesc);
      }
      if (!list.length && !cnList.length) {
        target.innerHTML = '<div class="kv-row"><div class="k"><span class="txt">—</span></div></div>';
        return;
      }
      let html = '';
      if (list.length) {
        const active = list.filter(function (s) { return removed.indexOf(s) < 0; });
        if (!active.length) {
          html += '<div class="kv-row"><div class="k"><span class="txt">' + esc(i18n.t('sources.allRemoved')) + '</span></div></div>';
        } else {
          html += active.map(function (s) {
            return '<div class="kv-row"><div class="k"><span class="txt mono">' + esc(s) + '</span></div>' +
              '<button class="src-del" data-action="source-del" data-src="' + esc(s) + '" aria-label="' + esc(i18n.t('sources.delete')) + '">✕</button></div>';
          }).join('');
        }
      }
      // 中国电台社区合集源：与上方 radio-browser 镜像一样提供逐条移除按钮（仅前端展示过滤，不影响实际拉取）
      if (cnList.length) {
        const activeCn = cnList.filter(function (s) { return removed.indexOf(s) < 0; });
        html += '<div class="kv-row"><div class="k"><span class="txt" style="opacity:.62">' + esc(i18n.t('sources.cnTitle')) + '</span></div></div>';
        if (!activeCn.length) {
          html += '<div class="kv-row"><div class="k"><span class="txt">' + esc(i18n.t('sources.cnAllRemoved')) + '</span></div></div>';
        } else {
          html += activeCn.map(function (s) {
            return '<div class="kv-row"><div class="k"><span class="txt mono">' + esc(s) + '</span></div>' +
              '<button class="src-del" data-action="source-del" data-src="' + esc(s) + '" aria-label="' + esc(i18n.t('sources.delete')) + '">✕</button></div>';
          }).join('');
        }
      }
      target.innerHTML = html;
    });
  }

  /* ---------- 科学加速代理 ---------- */
  const PROXY_LS_KEY = 'gr-proxy-url';
  const proxyState = { enabled: false, url: '', busy: false };

  // 连通性手动刷新 / 自动监测开关
  let connBusy = false;
  function refreshConn() {
    if (connBusy) return;
    connBusy = true;
    const btn = $('conn-refresh');
    if (btn) { btn.classList.add('busy'); btn.disabled = true; }
    api.connRefresh().then(function () {
      setTimeout(function () {
        api.status().then(renderStatusData);
        connBusy = false;
        if (btn) { btn.classList.remove('busy'); btn.disabled = false; }
      }, 3500);
    }).catch(function () {
      connBusy = false;
      if (btn) { btn.classList.remove('busy'); btn.disabled = false; }
    });
  }
  function toggleConnAuto() {
    const sw = $('conn-auto');
    if (!sw) return;
    const want = sw.getAttribute('aria-checked') !== 'true';
    sw.classList.toggle('on', want);
    sw.setAttribute('aria-checked', want ? 'true' : 'false');
    api.connAutoSet(want).then(function (res) {
      if (res && typeof res.enabled === 'boolean') {
        sw.classList.toggle('on', res.enabled);
        sw.setAttribute('aria-checked', res.enabled ? 'true' : 'false');
      }
    }).catch(function () { api.status().then(renderStatusData); });
  }

  // 中继开关（同步到飞牛音乐）
  let relayEnabled = true;
  let relayBusy = false;

  function toggleRelay() {
    if (relayBusy) return;
    relayBusy = true;
    api.relaySet(!relayEnabled).then(function (res) {
      relayBusy = false;
      if (res && res.ok) relayEnabled = !!res.enabled;
      api.status().then(renderStatusData);   // 刷新开关 + 拓扑
    }).catch(function () {
      relayBusy = false;
      api.status().then(renderStatusData);
    });
  }

  function tfmt(key, vars) {
    let s = i18n.t(key);
    Object.keys(vars || {}).forEach(function (k) {
      s = s.replace('{' + k + '}', String(vars[k]));
    });
    return s;
  }

  function proxyMsg(text, ok) {
    const el = $('proxy-msg');
    if (!el) return;
    el.textContent = text || '';
    el.classList.toggle('ok', !!ok);
    el.classList.toggle('err', !!text && !ok);
  }

  function applyProxyState(st) {
    if (!st) { proxyMsg(i18n.t('proxy.loadFail'), false); return; }
    proxyState.enabled = !!st.enabled;
    let url = st.url || '';
    if (!url) {
      try { url = localStorage.getItem(PROXY_LS_KEY) || ''; } catch (e) {}
    }
    proxyState.url = url;
    const input = $('proxy-url');
    const sw = $('proxy-switch');
    if (input && !input.value) input.value = url;
    if (sw) {
      sw.classList.toggle('on', proxyState.enabled);
      sw.setAttribute('aria-checked', proxyState.enabled ? 'true' : 'false');
    }
  }

  function renderProxyCard() {
    const el = $('settings-proxy');
    if (!el) return;
    proxyMsg('');
    el.innerHTML =
      '<div class="proxy-card">' +
        '<div class="proxy-top">' +
          '<div class="proxy-desc">' + esc(i18n.t('proxy.desc')) + '</div>' +
          '<button class="switch" id="proxy-switch" role="switch" aria-checked="false" aria-label="科学加速"><span class="knob"></span></button>' +
        '</div>' +
        '<div class="proxy-row">' +
          '<input type="text" id="proxy-url" class="proxy-input" spellcheck="false" autocomplete="off" placeholder="' + esc(i18n.t('proxy.inputPh')) + '" />' +
          '<button class="proxy-test" id="proxy-test"><svg width="14" height="14"><use href="#i-bolt"/></svg><span>' + esc(i18n.t('proxy.test')) + '</span></button>' +
        '</div>' +
        '<div class="proxy-msg" id="proxy-msg"></div>' +
        '<div class="proxy-hint">' + esc(i18n.t('proxy.hint')) + '</div>' +
      '</div>';
    applyProxyState({ enabled: proxyState.enabled, url: proxyState.url });

    $('proxy-switch').addEventListener('click', function () {
      if (proxyState.busy) return;
      const input = $('proxy-url');
      const url = (input.value || '').trim();
      if (!proxyState.enabled && !url) { proxyMsg(i18n.t('proxy.needUrl'), false); return; }
      const enabling = !proxyState.enabled;
      proxyState.busy = true;
      proxyMsg('…');
      api.proxySet(enabling ? url : '', enabling).then(function (res) {
        proxyState.busy = false;
        if (res && res.ok) {
          if (enabling) {
            try { localStorage.setItem(PROXY_LS_KEY, url); } catch (e) {}
            proxyState.enabled = true; proxyState.url = url;
            proxyMsg(i18n.t('proxy.enabled'), true);
          } else {
            proxyState.enabled = false;
            proxyMsg(i18n.t('proxy.disabled'), true);
          }
          applyProxyState({ enabled: proxyState.enabled, url: proxyState.url });
        } else {
          proxyMsg((res && res.error) || 'error', false);
        }
      });
    });

    $('proxy-test').addEventListener('click', function () {
      if (proxyState.busy) return;
      const input = $('proxy-url');
      const url = (input.value || '').trim();
      if (!url) { proxyMsg(i18n.t('proxy.needUrl'), false); return; }
      proxyState.busy = true;
      proxyMsg('…');
      api.proxyTest(url).then(function (res) {
        proxyState.busy = false;
        if (res && res.ok) {
          try { localStorage.setItem(PROXY_LS_KEY, url); } catch (e) {}
          // 测试通过 → 保存并启用
          api.proxySet(url, true).then(function (sres) {
            if (sres && sres.ok) {
              proxyState.enabled = true; proxyState.url = url;
              applyProxyState({ enabled: true, url: url });
            }
          });
          proxyMsg(tfmt('proxy.testOk', { ms: res.ms }), true);
        } else {
          proxyMsg(tfmt('proxy.testFail', { err: (res && res.error) || '' }), false);
        }
      });
    });
  }

  /* ---------- 事件绑定（委托） ---------- */
  function bindEvents() {
    // TabBar
    $('tab-bar').addEventListener('click', function (e) {
      const tab = e.target.closest('.tab-item');
      if (tab) switchView(tab.getAttribute('data-tab'));
    });

    // 分类详情页返回键
    $('btn-back').addEventListener('click', function () {
      // hist-back: 优先退 history 栈（与系统边缘滑动同一路径），栈底则回主页
      const fallback = this.getAttribute('data-back') || 'home';
      if (window.history.state && window.history.state.fnv && window.history.length > 1) {
        window.history.back();
      } else {
        switchView(fallback);
      }
    });


    // 主容器（视图内交互）
    $('view-container').addEventListener('click', function (e) {
      // 拖拽结束后浏览器补发的 click 吞掉，避免误进入分类
      if (suppressCardClick && e.target.closest('.cat-card')) {
        suppressCardClick = false;
        e.stopPropagation();
        return;
      }
      // 长按刚出叉：紧随的 click 只吞掉，不触发"点别处收起"
      if (Date.now() - delJustShown < 400 && e.target.closest('.cat-card') && !e.target.closest('.cc-del, .cc-black')) {
        e.stopPropagation();
        return;
      }
      const blackEl = e.target.closest('.cc-black');
      if (blackEl) {
        const card0 = blackEl.closest('.cat-card');
        if (card0) {
          store.catBlack.add(catCardItem(card0));
          hideAllDelete();
          toastCat(i18n.t('catfav.banned'));
          renderPreferences();
        }
        return;
      }
      const delEl = e.target.closest('.cc-del');
      if (delEl) {
        const card = delEl.closest('.cat-card');
        if (card.classList.contains('armed')) {
          doDeleteCard(card);
        } else {
          hideAllDelete();
          card.classList.add('del-mode', 'armed');
          armDelAutoHide();
        }
        return;
      }
      // 首页标签卡：双击收藏 / 单击延后执行原导航（覆盖 random/hot/cat/manual-*）
      const catTapCard = e.target.closest('.cat-card:not(.fav-card)');
      if (catTapCard && !e.target.closest('.cc-del, .cc-black')) {
        const tapId = catCardId(catTapCard);
        const nowTap = Date.now();
        if (tapId === lastCatTap.id && nowTap - lastCatTap.at < 320 && lastCatTap.timer) {
          clearTimeout(lastCatTap.timer);
          const on = store.catFav.toggle(catCardItem(catTapCard));
          refreshCatCardFav(catTapCard);
          if (currentView === 'favorites') renderPreferences();
          toastCat(on ? i18n.t('tab.preferences') : i18n.t('catfav.remove'));
          lastCatTap = { id: '', at: 0, timer: null };
          e.stopPropagation();
          return;
        }
        if (lastCatTap.timer) clearTimeout(lastCatTap.timer);
        const tapEl = e.target.closest('[data-action]') || catTapCard;
        const timer = setTimeout(function () { runCatCardAction(tapEl); }, 320);
        lastCatTap = { id: tapId, at: nowTap, timer: timer };
        e.stopPropagation();
        return;
      }
      // 收藏页标签卡：双击取消收藏 / 单击延后打开分类（✕ 已去掉，靠手势）
      const favTapCard = e.target.closest('#catfav-list .fav-card');
      if (favTapCard) {
        const fid = favTapCard.getAttribute('data-catid') || '';
        const nowFav = Date.now();
        if (fid === lastFavTap.id && nowFav - lastFavTap.at < 320 && lastFavTap.timer) {
          clearTimeout(lastFavTap.timer);
          store.catFav.remove(fid);
          renderPreferences();
          refreshAllCatCardFav();
          toastCat(i18n.t('catfav.remove'));
          lastFavTap = { id: '', at: 0, timer: null };
          e.stopPropagation();
          return;
        }
        if (lastFavTap.timer) clearTimeout(lastFavTap.timer);
        const favTimer = setTimeout(function () {
          openCatCardItem(store.catFav.list().find(function (x) { return x.id === fid; }));
        }, 320);
        lastFavTap = { id: fid, at: nowFav, timer: favTimer };
        e.stopPropagation();
        return;
      }
      // 首页动态分组：点标题折叠/展开卡片
      const foldHead = e.target.closest('.group-fold-head');
      if (foldHead) {
        const gkey = foldHead.getAttribute('data-foldgroup') || '';
        const nowFolded = !groupFolded(gkey);
        setGroupFolded(gkey, nowFolded);
        foldHead.setAttribute('aria-expanded', nowFolded ? 'false' : 'true');
        const chev = foldHead.querySelector('.group-fold-chev');
        if (chev) chev.classList.toggle('folded', nowFolded);
        const grid = $(foldGridId(gkey));
        if (grid) grid.classList.toggle('folded', nowFolded);
        return;
      }
      // 设置页：中继开关 / 连通性刷新 / 自动监测开关
      if (e.target.closest('#relay-switch')) { toggleRelay(); return; }
      if (e.target.closest('#conn-refresh')) { refreshConn(); return; }
      if (e.target.closest('#conn-auto')) { toggleConnAuto(); return; }
      // 电台卡滑动操作（收藏 / 拉黑）
      const sact = e.target.closest('.sact');
      if (sact) {
        const wrap = sact.closest('.station-wrap');
        const st = stationOf(wrap ? wrap.getAttribute('data-uuid') : null);
        const act = sact.getAttribute('data-action');
        collapseStationRows();
        if (st) {
          if (act === 'fav') { store.favorites.toggle(st); }
          else if (act === 'black') { store.blacklist.add(st); if (wrap) wrap.remove(); }
        }
        updatePlayerUI();
        return;
      }

      const stationEl = e.target.closest('.station');
      const actionEl = e.target.closest('[data-action]');

      // 处理带 data-action 的按钮（播放、随机、跳转等）
      if (actionEl) {
        const action = actionEl.getAttribute('data-action');
        if (action === 'play') {
          const st = stationOf(actionEl.closest('.station').getAttribute('data-uuid'));
          if (st) playStation(st);
          return;
        }
        if (action === 'manual-play') {
          const uuid = actionEl.getAttribute('data-uuid');
          const st = manualStationList().find(function (s) { return s.stationuuid === uuid; });
          if (st) playStation(st);
          return;
        }
        if (action === 'unfav') {
          const st = stationOf(actionEl.closest('.station').getAttribute('data-uuid'));
          if (st) { store.favorites.remove(st.stationuuid); renderPreferences(); updatePlayerUI(); }
          return;
        }
        if (action === 'unblack') {
          const st = stationOf(actionEl.closest('.station').getAttribute('data-uuid'));
          if (st) { store.blacklist.remove(st.stationuuid); renderPreferences(); }
          return;
        }
        if (action === 'catfav-open' || action === 'catfav-remove' || action === 'catblack-restore') {
          const id = actionEl.getAttribute('data-catid');
          if (action === 'catfav-open') {
            openCatCardItem(store.catFav.list().find(function (x) { return x.id === id; }));
          } else if (action === 'catfav-remove') {
            store.catFav.remove(id); renderPreferences(); refreshAllCatCardFav();
          } else {
            store.catBlack.remove(id); renderPreferences();
          }
          return;
        }
        if (action === 'random') { playRandom(); return; }
        if (action === 'hot') { openCategory('hot', 'hot', i18n.t('home.hot')); return; }
        if (action === 'manual-add') { switchView('settings'); return; }
        if (action === 'cat') {
          const type = actionEl.getAttribute('data-type') || 'genre';
          const title = actionEl.getAttribute('data-title') || '';
          if (type === 'country') {
            openCategory('country', actionEl.getAttribute('data-code') || '', title);
          } else if (type === 'language') {
            openCategory('language', actionEl.getAttribute('data-lang') || '', title);
          } else if (type === 'decade') {
            openCategory('decade', actionEl.getAttribute('data-tag') || '', title);
          } else {
            openCategory('genre', actionEl.getAttribute('data-tag') || '', title);
          }
          return;
        }
        if (action === 'country') {
          searchCountry = actionEl.getAttribute('data-code') || '';
          renderSearchChips(); doSearch(); return;
        }
        if (action === 'tag') {
          searchTag = actionEl.getAttribute('data-tag') || '';
          renderSearchChips(); doSearch(); return;
        }
        if (action === 'suggest') {
          const stype = actionEl.getAttribute('data-stype') || '';
          const sval = actionEl.getAttribute('data-svalue') || '';
          if (stype === 'tag') searchTag = sval;
          else if (stype === 'country') searchCountry = sval;
          $('search-input').value = '';
          renderSuggest('');
          renderSearchChips(); doSearch(); return;
        }
        if (action === 'check-update') { checkUpdate(); return; }
        if (action === 'guide-open') { switchView('guide'); return; }
        if (action === 'clear-history') { store.history.clear(); renderHistory(); renderSettings(); return; }
        if (action === 'restore-hidden') { store.hiddenCats.clear(); renderHome(); renderSettings(); return; }
        if (action === 'manual-del') {
          store.manual.remove(actionEl.getAttribute('data-uuid'));
          renderStationsCard();
          renderHome();
          return;
        }
        if (action === 'source-del') {
          const src = actionEl.getAttribute('data-src');
          if (!actionEl.classList.contains('armed')) {
            // 第一次点：变红进入确认态，其它已 armed 的复原
            document.querySelectorAll('.src-del.armed').forEach(function (b) { b.classList.remove('armed'); });
            actionEl.classList.add('armed');
            return;
          }
          // 第二次点：真删除
          const rm = removedSources();
          if (rm.indexOf(src) < 0) rm.push(src);
          saveRemovedSources(rm);
          renderSources();
          flashSourcesMsg(i18n.t('sources.removed'));
          return;
        }
      }

      // 点击 station 卡片（非按钮区）→ 播放
      if (stationEl && !actionEl) {
        const st = stationOf(stationEl.getAttribute('data-uuid'));
        if (st) playStation(st);
      }
    });

    // 搜索输入（防抖）
    $('search-input').addEventListener('input', function () {
      renderSuggest(($('search-input').value || '').trim());  // 建议即时跟随输入
      clearTimeout(searchTimer);
      searchTimer = setTimeout(doSearch, 400);
    });

    // 顶栏：主题循环（auto → light → dark）+ 语言切换
    $('btn-theme').addEventListener('click', function () {
      const order = ['auto', 'light', 'dark'];
      const cur = store.theme.get();
      store.theme.set(order[(order.indexOf(cur) + 1) % order.length]);
      updateThemeIcon();
    });
    // 手动刷新：原地重拉数据并重绘当前视图（不 reload，避免跳回首页）
    $('btn-refresh').addEventListener('click', function () {
      var b = this;
      if (b.classList.contains('spinning')) return;
      b.classList.add('spinning');
      var done = function () {
        setTimeout(function () { b.classList.remove('spinning'); }, 1000);
      };
      try {
        Promise.all([loadCountriesAndTags(), loadCategories()]).then(function () {
          switchView(currentView);
          if (currentView === 'settings') {
            renderSources();
            api.status().then(renderStatusData);
          } else if (currentView === 'favorites') renderPreferences();
          else if (currentView === 'history') renderHistory();
          else if (currentView === 'category' && currentCategory) renderCategory();
          done();
        }).catch(done);
      } catch (e) { done(); }
    });
    $('btn-lang').addEventListener('click', function () {
      store.lang.set(i18n.lang() === 'zh' ? 'en' : 'zh');
      i18n.apply();
      applyAllText();
      updateLangBtn();
    });

    // 底部一体化面板：正在播放行
    $('player-bar').addEventListener('click', function (e) {
      if (e.target.closest('#pb-toggle')) { player.toggle(); return; }
      if (e.target.closest('#pb-fav')) {
        const st = player.state.current;
        if (st) { store.favorites.toggle(st); updatePlayerUI(); }
        return;
      }
      if (e.target.closest('#pb-list')) { if (!player.state.current) return; openQueue(); return; }
      openSheet();
    });

    // 播放器卡片：点遮罩关闭 / 关闭按钮
    $('player-sheet').addEventListener('click', function (e) {
      if (!e.target.closest('.ps-card')) { closeSheet(); }
    });
    // 队列：点遮罩 / 关闭按钮关闭；点条目切换电台
    $('qs-close').addEventListener('click', closeQueue);
    $('ver-close').addEventListener('click', closeVerSheet);
    $('ver-sheet').addEventListener('click', function (e) { if (!e.target.closest('.ver-card')) closeVerSheet(); });
    $('queue-sheet').addEventListener('click', function (e) {
      if (!e.target.closest('.qs-card')) { closeQueue(); }
      const item = e.target.closest('.qs-item');
      if (item) { const st = stationOf(item.getAttribute('data-uuid')); if (st) { playStation(st); renderQueue(); } }
    });
    bindSheetSwipe();

    // 键盘弹出时 Dock 滑出隐藏（不上移）
    bindKeyboardDock();

    // 全屏 sheet
    $('ps-toggle').addEventListener('click', function () { player.toggle(); });
    $('ps-fav').addEventListener('click', function () {
      const st = player.state.current;
      if (!st) return;
      store.favorites.toggle(st);
      updatePlayerUI();
    });
    $('ps-vol-toggle').addEventListener('click', function () {
      const v = player.state.volume > 0 ? 0 : 0.8;
      player.setVolume(v);
      $('ps-volume').value = Math.round(v * 100);
    });
    $('ps-volume').addEventListener('input', function () {
      player.setVolume(this.value / 100);
    });
    // vol-drag: 卡片是 touch-action:none（为滑动手势），触屏下原生 range 拖不动。
    // 用 pointer 事件自己接管触摸拖动；鼠标仍走原生，避免重复。
    (function () {
      const el = $('ps-volume');
      if (!el) return;
      let dragging = false, pid = null;
      function apply(clientX) {
        const r = el.getBoundingClientRect();
        if (!r.width) return;
        let ratio = (clientX - r.left) / r.width;
        ratio = Math.max(0, Math.min(1, ratio));
        el.value = Math.round(ratio * 100);
        player.setVolume(ratio);
      }
      el.addEventListener('pointerdown', function (e) {
        if (e.pointerType === 'mouse') return;   // 鼠标走原生 input
        dragging = true; pid = e.pointerId;
        try { el.setPointerCapture(pid); } catch (err) {}
        apply(e.clientX);
        if (e.cancelable) e.preventDefault();
      });
      el.addEventListener('pointermove', function (e) {
        if (!dragging || e.pointerId !== pid) return;
        apply(e.clientX);
        if (e.cancelable) e.preventDefault();
      });
      function end(e) {
        if (!dragging || (pid !== null && e.pointerId !== pid)) return;
        dragging = false; pid = null;
      }
      el.addEventListener('pointerup', end);
      el.addEventListener('pointercancel', end);
    })();
  }

  /* ---------- 顶栏按钮 / 播放卡片手势 / Dock 键盘 ---------- */
  const THEME_ICONS = { auto: '#i-theme-auto', light: '#i-sun', dark: '#i-moon' };

  function updateThemeIcon() {
    const use = $('theme-icon');
    if (use) use.setAttribute('href', THEME_ICONS[store.theme.get()] || '#i-theme-auto');
  }

  function updateLangBtn() {
    $('btn-lang').textContent = i18n.lang() === 'zh' ? 'EN' : '中';
  }

  function syncBodyLock() {
    const any = $('player-sheet').classList.contains('open') ||
                $('queue-sheet').classList.contains('open') ||
                ($('ver-sheet') && $('ver-sheet').classList.contains('open'));
    document.body.classList.toggle('sheet-open', any);
  }
  function openSheet() {
    $('player-sheet').classList.add('open');
    $('player-sheet').setAttribute('aria-hidden', 'false');
    syncBodyLock();
  }
  function closeSheet() {
    $('player-sheet').classList.remove('open');
    $('player-sheet').setAttribute('aria-hidden', 'true');
    syncBodyLock();
  }
  function openQueue() {
    renderQueue();
    $('queue-sheet').classList.add('open');
    $('queue-sheet').setAttribute('aria-hidden', 'false');
    syncBodyLock();
  }
  function closeQueue() {
    $('queue-sheet').classList.remove('open');
    $('queue-sheet').setAttribute('aria-hidden', 'true');
    syncBodyLock();
  }
  function renderQueue() {
    const listEl = $('qs-list');
    if (!listEl) return;
    const cur = player.state.current;
    const items = filterBlacklisted(store.history.list().map(function (h) { return h.station; }));
    if (!items.length) {
      listEl.innerHTML = emptyHtml(i18n.t('queue.empty'), i18n.t('queue.emptySub'));
      return;
    }
    items.forEach(function (st) { stationsCache[st.stationuuid] = st; });
    listEl.innerHTML = items.map(function (st) {
      const on = cur && cur.stationuuid === st.stationuuid;
      return '<button class="qs-item' + (on ? ' playing' : '') + '" data-uuid="' + esc(st.stationuuid) + '">' +
        '<span class="qs-cover">' + coverHtml(st) + '</span>' +
        '<span class="qs-meta"><span class="qs-name">' + esc(st.name) + '</span>' +
        '<span class="qs-info">' + esc(stationInfo(st)) + '</span></span>' +
        (on ? '<span class="qs-eq"><i></i><i></i><i></i></span>' : '') +
      '</button>';
    }).join('');
  }

  // 播放器卡片手势：pointer + rAF + 方向锁，防抖、锁背景滚动（0.0.19 回退语义）
  // 左滑收藏+退出 / 右滑拉黑+退出 / 上滑退出 / 下滑下一首（不退出）
  function bindSheetSwipe() {
    const card = $('ps-card');
    const sheet = $('player-sheet');
    if (!card) return;
    let sx = 0, sy = 0, dx = 0, dy = 0;
    let axis = null, tracking = false, pid = null, raf = 0;

    function isControl(t) { return t && t.closest && t.closest('button, input, .ps-volume, .ps-close'); }
    function apply() {
      raf = 0;
      let mx = 0, my = 0, rot = 0;
      if (axis === 'x') { mx = Math.max(-200, Math.min(200, dx * 0.7)); rot = mx * 0.035; }
      else if (axis === 'y') { my = Math.max(-160, Math.min(160, dy * 0.7)); }
      card.style.setProperty('--sw-x', mx.toFixed(1) + 'px');
      card.style.setProperty('--sw-y', my.toFixed(1) + 'px');
      card.style.setProperty('--sw-r', rot.toFixed(2) + 'deg');
    }
    function clear() {
      card.classList.remove('dragging');
      card.style.removeProperty('--sw-x');
      card.style.removeProperty('--sw-y');
      card.style.removeProperty('--sw-r');
      if (raf) { cancelAnimationFrame(raf); raf = 0; }
    }
    function down(e) {
      if (isControl(e.target)) return;
      tracking = true; pid = e.pointerId; axis = null; dx = dy = 0;
      sx = e.clientX; sy = e.clientY;
      card.classList.add('dragging');
      try { card.setPointerCapture(pid); } catch (err) {}
    }
    function move(e) {
      if (!tracking || e.pointerId !== pid) return;
      dx = e.clientX - sx; dy = e.clientY - sy;
      if (!axis) {
        const ax = Math.abs(dx), ay = Math.abs(dy);
        if (Math.max(ax, ay) < 10) return;
        axis = ax > ay ? 'x' : 'y';
      }
      if (e.cancelable) e.preventDefault();   // 锁背景滚动
      if (!raf) raf = requestAnimationFrame(apply);
    }
    function up(e) {
      if (!tracking) return;
      tracking = false; clear();
      const ax = Math.abs(dx), ay = Math.abs(dy);
      const st = player.state.current;
      if (ax < 10 && ay < 10) { dx = dy = 0; axis = null; return; }  // 短按：无操作
      if (axis === 'x' && ax > 70) {
        if (dx < 0) {
          if (st && !store.favorites.has(st.stationuuid)) {
            store.favorites.toggle(st);
            const fav = $('ps-fav');
            if (fav) { fav.classList.remove('fav-pop'); void fav.offsetWidth; fav.classList.add('fav-pop'); }
          }
          closeSheet(); refreshAfterSheetGesture();
        } else {
          if (st) store.blacklist.add(st);
          closeSheet(); refreshAfterSheetGesture();
        }
      } else if (axis === 'y' && ay > 70) {
        if (dy < 0) { closeSheet(); }                 // 上滑：退出
        else { playNext(); }                    // 下滑：下一首（不退出卡片）
      }
      dx = dy = 0; axis = null;
    }
    card.addEventListener('pointerdown', down);
    card.addEventListener('pointermove', move, { passive: false });
    card.addEventListener('pointerup', up);
    card.addEventListener('pointercancel', up);
    // 兜底：卡片上的 touchmove 直接拦下，彻底挡住背景列表滚动
    sheet.addEventListener('touchmove', function (e) {
      // vol-drag: 音量条自己用 pointer 接管，touchmove 不能拦，否则拖动被吞
      if (e.target.closest && e.target.closest('.ps-volume')) return;
      if (e.target.closest && e.target.closest('#ps-card') && e.cancelable) e.preventDefault();
    }, { passive: false });
  }

  // 播放卡片手势后：同步心形/黑名单状态，黑名单电台从当前列表移除
  function refreshAfterSheetGesture() {
    updatePlayerUI();
    if (currentView === 'favorites') { renderPreferences(); return; }
    if (currentView === 'history') { renderHistory(); return; }
    const cur = player.state.current;
    if (cur && store.blacklist.has(cur.stationuuid)) {
      document.querySelectorAll('.station').forEach(function (el) {
        if (el.getAttribute('data-uuid') === cur.stationuuid) el.remove();
      });
    }
  }

  // 键盘弹出时把 Dock 钉在物理屏幕底部——永不隐藏、不随键盘上浮。
  // 判定只用「视口几何」，不用 focusin/focusout：键盘收起时输入框常仍保持焦点，
  // 靠 focusout 复位会漏 → Dock 永久消失（0.0.31 的坑）。视口高度恢复即自动复位。
  //   iOS：fixed;bottom:0 跟随 visualViewport 被顶起 → 用 vv.offsetTop 实时 translateY 拉回；
  //   Android adjustResize：layout viewport 缩小 → 用键盘弹出前的高度做 top 绝对锚定。
  // 键盘弹出时把 Dock 钉在物理屏幕底部——用「隐形探针」实时测量当前视口底，
  // 每帧精确补偿，杜绝 0.0.31~33 的隐藏/上浮/收起跳动。
  // 原理：探针与 dock 同为 position:fixed;bottom:0，跟随视口的方式完全一致。
  //   dy = 物理屏底(baseBottom) - 当前视口底(探针位置) ；dock transform = translateY(dy)。
  //   合成位置恒为物理屏底，键盘动画任意帧都不动；收起时探针回到物理底，dy 平滑归零，
  //   因与探针同帧读取，不会「补偿提前清零、bottom:0 还没恢复」的上跳。
  // 完全不读 innerHeight / visualViewport 猜测、不改 top/bottom、不做隐藏。
  function bindKeyboardDock() {
    const dock = $('bottom-dock') || $('tab-bar');
    if (!dock) return;
    // Invisible probe is fixed;bottom:0 like the dock; its top = current viewport bottom.
    const probe = document.createElement('div');
    probe.style.cssText = 'position:fixed;bottom:0;left:0;width:0;height:0;visibility:hidden;pointer-events:none;z-index:-1';
    (document.body || document.documentElement).appendChild(probe);
    const probeBottom = function () { return probe.getBoundingClientRect().top; };
    // Physical screen bottom: calibrated only at init / orientation change; never during KB animation.
    // Old code kept reassigning baseBottom mid-collapse -> dy step -> dock jumped up.
    // Calibrate synchronously at bind time (no keyboard yet) = physical screen bottom.
    let baseBottom = probeBottom();
    let lastDy = 0;
    let raf = 0;

    function apply() {
      raf = 0;
      const pb = probeBottom();
      if (baseBottom === null) { baseBottom = pb; return; }
      const dy = Math.max(0, baseBottom - pb);
      if (dy > 0.5) {
        dock.style.transform = 'translateZ(0) translateY(' + dy + 'px)';
        lastDy = dy;
      } else if (lastDy > 0) {
        // KB fully closed: pb==baseBottom, dock already at physical bottom -> clear, no jump
        dock.style.transform = '';
        lastDy = 0;
      }
      // Do NOT touch baseBottom here: keeps dy continuous, no bounce on close.
    }
    function schedule() { if (!raf) raf = requestAnimationFrame(apply); }

    if (window.visualViewport) {
      window.visualViewport.addEventListener('resize', schedule);
      window.visualViewport.addEventListener('scroll', schedule);
    }
    window.addEventListener('resize', schedule);
    window.addEventListener('orientationchange', function () {
      baseBottom = null; lastDy = 0; dock.style.transform = '';
      schedule();
    });
    document.addEventListener('focusin', schedule, true);
    document.addEventListener('focusout', schedule, true);
    window.addEventListener('blur', schedule);
  }

  // 电台卡片滑动操作：左滑拉黑 / 右滑收藏（露出操作按钮）
  let openStationRow = null;

  function collapseStationRows() {
    if (openStationRow) {
      openStationRow.style.transform = '';
      openStationRow.classList.remove('swiping');
      openStationRow = null;
    }
  }

  function bindStationSwipe() {
    const container = $('view-container');
    if (!container) return;
    let sx = 0, sy = 0, dx = 0, dy = 0, tracking = false, row = null;

    function finish(open) {
      tracking = false;
      if (!row) return;
      if (open) {
        const w = row.offsetWidth || 80;
        const dir = dx < 0 ? -1 : 1;
        row.style.transform = 'translateX(' + (dir * Math.min(80, w * 0.45)) + 'px)';
        row.classList.add('swiping');
        openStationRow = row;
      } else {
        row.style.transform = '';
        row.classList.remove('swiping');
      }
      row = null;
    }

    container.addEventListener('touchstart', function (e) {
      if (e.touches.length !== 1) return;
      const st = e.target.closest('.station');
      if (!st) { collapseStationRows(); return; }
      const wrap = st.closest('.station-wrap');
      if (!wrap) { collapseStationRows(); return; }
      // 点其它已展开行 → 收起
      if (openStationRow && openStationRow !== st) collapseStationRows();
      sx = e.touches[0].clientX; sy = e.touches[0].clientY;
      dx = dy = 0; tracking = true; row = st;
    }, { passive: true });

    container.addEventListener('touchmove', function (e) {
      if (!tracking || !row) return;
      dx = e.touches[0].clientX - sx;
      dy = e.touches[0].clientY - sy;
      const ax = Math.abs(dx), ay = Math.abs(dy);
      if (ax > ay && ax > 8) {
        row.classList.add('swiping');
        const lim = Math.max(-80, Math.min(80, dx * 0.6));
        row.style.transform = 'translateX(' + lim.toFixed(1) + 'px)';
      }
    }, { passive: true });

    container.addEventListener('touchend', function () {
      if (!tracking || !row) { collapseStationRows(); return; }
      const ax = Math.abs(dx), ay = Math.abs(dy);
      finish(ax > 40 && ax > ay * 1.3);
    });
    container.addEventListener('touchcancel', function () { finish(false); });
  }

  function playStation(station) {
    player.play(station);
    store.history.add(station);
    api.click(station.stationuuid);
  }

  async function playRandom() {
    $('view-home').classList.add('loading');
    try {
      const list = await api.random(20);
      const st = filterBlacklisted(list)[0] || null;
      if (st) playStation(st);
    } catch (e) {}
  }

  // 下一首：随机换一个非黑名单电台（尽量不同于当前）
  async function playNext() {
    const cur = player.state.current ? player.state.current.stationuuid : null;
    try {
      const list = await api.random(20);
      const all = filterBlacklisted(list);
      const st = all.find(function (s) { return s.stationuuid !== cur; }) || all[0] || null;
      if (st) playStation(st);
    } catch (e) {}
  }

  // 全局重刷文案（语言切换后）
  function applyAllText() {
    i18n.apply(document);
    switchView(currentView); // 触发标题 + 视图懒渲染重刷
    renderHome();
    refreshAllCatCardFav();
    renderSearchChips();
    if (currentView === 'category' && currentCategory) {
      renderCategory();
    }
    updatePlayerUI();
    renderQueue();
    updateLangBtn();
    updateThemeIcon();
  }

  /* ---------- 启动 ---------- */
  async function boot() {
    // hist-back: 栈底压一条 home，保证首个二级页有上一页可退；监听系统/手势返回
    if (window.history && window.history.replaceState) {
      try {
        if (!window.history.state || !window.history.state.fnv) {
          window.history.replaceState({ fnv: currentView }, '', window.location.href);
        }
      } catch (e) {}
      window.addEventListener('popstate', function (ev) {
        // 任何返回都先把可能开着的弹层收掉，保证界面与栈一致（不 pushState，避免困住用户）
        const sheetOpen = $('player-sheet') && $('player-sheet').classList.contains('open');
        const queueOpen = $('queue-sheet') && $('queue-sheet').classList.contains('open');
        const verOpen = $('ver-sheet') && $('ver-sheet').classList.contains('open');
        if (sheetOpen) closeSheet();
        if (queueOpen) closeQueue();
        if (verOpen) closeVerSheet();
        const st = ev.state;
        const target = (st && st.fnv) ? st.fnv : 'home';
        if (target !== currentView) {
          _histReplaying = true;
          try { switchView(target, true); } finally { _histReplaying = false; }
        } else if (target === 'home' && currentView === 'home') {
          // 已在栈底：补一条 home，让下一次手势仍有可退项（尽力而为，某些 WebView 无效）
          try { window.history.pushState({ fnv: 'home' }, '', '#/home'); } catch (e) {}
        }
      });
    }

    // 恢复主题与语言
    store.applyTheme(store.theme.get());
    i18n.setLang(store.lang.get());
    i18n.apply(document);
    updateThemeIcon();
    updateLangBtn();

    // 恢复音量
    player.setVolume(0.8);

    bindEvents();
    bindCardGestures();
    bindStationSwipe();

    // API 初始化（探测 /rb 中转，失败回退直连镜像竞速）；完成后再拉真实数据
    api.init().then(function (mode) {
      if (mode === 'direct') {
        console.info('[fnradio] API 直连模式（未检测到 /rb 中转）');
      }
      loadCountriesAndTags();
      loadCategories();
    }).catch(function () {
      renderHome();   // 探测失败也先渲染出分类卡（随机/热门卡可用，分类显示占位数）
      loadCategories();
    });

    // 播放器状态联动
    player.onChange(function (s) { updatePlayerUI(); renderQueue(); });
    updatePlayerUI();
    renderQueue();
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', boot);
  } else {
    boot();
  }
})();
