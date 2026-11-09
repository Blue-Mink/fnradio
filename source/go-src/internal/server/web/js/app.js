/* app.js — 主逻辑：视图路由 + 渲染 + 事件绑定 + 播放器 UI 联动 */
(function () {
  'use strict';

  /* ---------- 状态 ---------- */
  let currentView = 'home';
  const stationsCache = {};        // uuid -> station（点击时反查完整对象）
  let searchCountry = '';          // 选中国家码
  let searchTag = '';              // 选中标签
  let countries = [];              // 国家列表
  let tags = [];                   // 标签列表（前 N 常用）
  let searchTimer = null;

  /* ---------- DOM ---------- */
  const $ = function (id) { return document.getElementById(id); };

  /* ---------- 工具 ---------- */
  function esc(s) {
    return String(s == null ? '' : s)
      .replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;').replace(/'/g, '&#39;');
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
    const ch = (station.name || '?').trim().charAt(0).toUpperCase() || '♪';
    const ph = '<span class="ph">' + esc(ch) + '</span>';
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
      ? '<svg width="16" height="16"><use href="#i-pause"/></svg>'
      : '<svg width="16" height="16"><use href="#i-play"/></svg>';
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
      const btn = el.querySelector('.play');
      if (btn) {
        btn.innerHTML = on
          ? '<svg width="16" height="16"><use href="#i-pause"/></svg>'
          : '<svg width="16" height="16"><use href="#i-play"/></svg>';
      }
    });
  }

  /* ---------- 视图切换 ---------- */
  function switchView(name) {
    currentView = name;
    document.querySelectorAll('.view').forEach(function (v) {
      v.classList.toggle('active', v.getAttribute('data-view') === name);
    });
    document.querySelectorAll('.tab-item').forEach(function (t) {
      t.classList.toggle('active', t.getAttribute('data-tab') === name);
    });
    // 更新标题 + 返回按钮（分类详情页显示返回键，标题为分类名）
    const isCat = name === 'category';
    if (isCat && currentCategory) {
      $('page-title').textContent = currentCategory.title;
    } else {
      $('page-title').textContent = i18n.t('page.' + name);
    }
    const backBtn = $('btn-back');
    if (backBtn) backBtn.hidden = !isCat;
    // 懒渲染对应视图
    if (name === 'favorites') renderPreferences();
    if (name === 'history') renderHistory();
    if (name === 'settings') renderSettings();
    if (name === 'home') renderHome();
    if (name === 'search' && !$('search-result-list').children.length) doSearch(); // 首次进搜索页自动出热门
    window.scrollTo({ top: 0 });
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
    svg = svg.replace(/(stroke|fill)="#[0-9a-fA-F]{3,8}"/g, '$1="currentColor"');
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
    const sub = opts.sub
      ? '<span class="cc-count">' + esc(opts.sub) + '</span>' : '';
    // 可排序卡带拖拽手柄 + 删除徽章（长按出现）
    const handle = opts.handle
      ? '<span class="cc-handle"><svg width="15" height="15"><use href="#i-grip"/></svg></span>' : '';
    const del = opts.handle
      ? '<span class="cc-del"><svg width="11" height="11"><use href="#i-x"/></svg><span class="cc-del-txt">' + esc(i18n.t('home.deleteConfirm')) + '</span></span>' : '';
    return '<button class="cat-card' + (opts.handle ? ' reorderable' : '') + '" data-action="' + esc(opts.action) + '"' +
      ' data-type="' + esc(opts.type || '') + '"' +
      ' data-key="' + esc(opts.key || '') + '"' +
      ' data-title="' + esc(opts.name || '') + '"' + dataAttr + '>' +
      '<span class="cc-text"><span class="cc-name">' + esc(opts.name) + '</span>' + sub + '</span>' +
      '<span class="cc-icon">' + (opts.iconSvg || '<svg width="18" height="18"><use href="#i-music"/></svg>') + '</span>' +
      handle + del +
    '</button>';
  }

  function countSub(count) {
    const n = parseInt(count || 0, 10);
    return n > 0 ? n.toLocaleString() + ' ' + i18n.t('search.resultCount').trim() : '';
  }

  function setHomeGroup(id, html) {
    const el = $(id);
    if (el) el.innerHTML = html;
  }

  // 按已存顺序渲染一组分类卡（过滤已隐藏的卡）
  function renderCatGroup(group, cards, mapper) {
    const visible = cards.filter(function (c) { return !store.hiddenCats.has(group, mapper(c).key); });
    const ordered = store.order.apply(group, visible, function (c) { return mapper(c).key; });
    return ordered.map(function (c) { return catCardHtml(mapper(c)); }).join('');
  }

  function renderHome() {
    // 分类（快速）：随机 + 热门
    setHomeGroup('home-quick', catCardHtml({
      action: 'random', type: 'quick', key: 'random',
      name: i18n.t('home.random'), sub: i18n.t('quick.randomSub'),
      iconSvg: '<svg width="18" height="18"><use href="#i-shuffle"/></svg>',
    }) + catCardHtml({
      action: 'hot', type: 'quick', key: 'hot',
      name: i18n.t('home.hot'), sub: i18n.t('home.hotSub'),
      iconSvg: '<svg width="18" height="18"><use href="#i-flame"/></svg>',
    }));

    setHomeGroup('home-genres', renderCatGroup('genres', homeCats.genres || [], function (c) {
      return { action: 'cat', type: 'genre', key: c.name, name: catLabel(c.name, c.label), handle: true,
        sub: countSub(c.count), iconSvg: catIcon(c.icon), data: { tag: c.name, label: c.label || '' } };
    }));

    setHomeGroup('home-decades', renderCatGroup('decades', homeCats.decades || [], function (c) {
      return { action: 'cat', type: 'decade', key: c.name, name: catLabel(c.name, c.label), handle: true,
        sub: countSub(c.count), iconSvg: catIcon(c.icon), data: { tag: c.name, label: c.label || '' } };
    }));

    setHomeGroup('home-countries', renderCatGroup('countries', homeCats.countries || [], function (c) {
      return { action: 'cat', type: 'country', key: c.code, name: catLabel(c.name, c.label), handle: true,
        sub: countSub(c.count), iconSvg: countryIcon(c.code), data: { code: c.code, label: c.name } };
    }));

    setHomeGroup('home-languages', renderCatGroup('languages', homeCats.languages || [], function (c) {
      return { action: 'cat', type: 'language', key: c.name, name: catLabel(c.name, c.label), handle: true,
        sub: countSub(c.count), iconSvg: '<svg width="18" height="18"><use href="#i-globe"/></svg>',
        data: { lang: c.name, label: c.name } };
    }));

    setHomeGroup('home-manual', renderManualCards());
  }

  // 拉取 relay 分组分类（流派/年龄/国家/语言）
  async function loadCategories() {
    try {
      const data = await api.categories();
      if (data && typeof data === 'object') {
        if (Array.isArray(data.genres)) homeCats.genres = data.genres;
        if (Array.isArray(data.decades)) homeCats.decades = data.decades;
        if (Array.isArray(data.countries)) homeCats.countries = data.countries;
        if (Array.isArray(data.languages)) homeCats.languages = data.languages;
      }
    } catch (e) {}
    renderHome();
  }

  /* ---------- 手动添加 ---------- */
  function manualStationList() { return store.manual.list(); }

  function renderManualCards() {
    const list = manualStationList();
    let html = catCardHtml({
      action: 'manual-add', type: 'manual', key: '__add__',
      name: i18n.t('manual.addCard'), sub: i18n.t('manual.emptySub'),
      iconSvg: '<svg width="18" height="18"><use href="#i-plus"/></svg>',
    });
    const ordered = store.order.apply('manual', list, function (s) { return s.stationuuid; });
    html += ordered.map(function (s) {
      return catCardHtml({
        action: 'manual-play', type: 'manual', key: s.stationuuid, handle: true,
        name: s.name, sub: '', iconSvg: '<svg width="18" height="18"><use href="#i-music"/></svg>',
        data: { uuid: s.stationuuid },
      });
    }).join('');
    return html;
  }

  /* ---------- 首页卡片：拖拽手柄排序 + 长按删除 ---------- */
  const GROUP_BY_ID = {
    'home-genres': 'genres', 'home-decades': 'decades',
    'home-countries': 'countries', 'home-languages': 'languages',
    'home-manual': 'manual',
  };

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

  // 直接拖拽手柄排序（无长按）：按住手柄即可拖动换位
  function bindReorder() {
    const container = $('view-home');
    if (!container) return;
    let drag = null;   // {grid, card, ph}

    function clearDrag() {
      if (!drag) return;
      const ph = drag.ph, card = drag.card, grid = drag.grid;
      if (ph && ph.parentNode) {
        ph.parentNode.insertBefore(card, ph);
        ph.parentNode.removeChild(ph);
      }
      card.classList.remove('dragging');
      card.style.cssText = '';
      grid.classList.remove('reordering');
      saveGroupOrder(grid);
      drag = null;
    }

    container.addEventListener('pointerdown', function (e) {
      const handle = e.target.closest('.cc-handle');
      if (!handle) return;
      const card = handle.closest('.cat-card');
      if (!card || !isReorderableCard(card)) return;
      const grid = card.closest('.cat-grid');
      if (!grid || !GROUP_BY_ID[grid.id]) return;
      if (e.cancelable) e.preventDefault();
      const ph = card.cloneNode(false);
      ph.className = 'cat-placeholder';
      ph.removeAttribute('data-action'); ph.removeAttribute('data-key'); ph.removeAttribute('data-type');
      card.parentNode.insertBefore(ph, card.nextSibling);
      grid.classList.add('reordering');
      card.classList.add('dragging');
      drag = { grid: grid, card: card, ph: ph };
    });

    container.addEventListener('pointermove', function (e) {
      if (!drag) return;
      if (e.cancelable) e.preventDefault();
      const el = document.elementFromPoint(e.clientX, e.clientY);
      const target = el && el.closest('.cat-card');
      if (target && target !== drag.card && target.parentNode === drag.grid && isReorderableCard(target)) {
        const r = target.getBoundingClientRect();
        const after = e.clientX > r.left + r.width / 2 || e.clientY > r.top + r.height / 2;
        if (after) target.parentNode.insertBefore(drag.ph, target.nextSibling);
        else target.parentNode.insertBefore(drag.ph, target);
      }
    });

    container.addEventListener('pointerup', clearDrag);
    container.addEventListener('pointercancel', clearDrag);
  }

  // 长按卡片 → 显示删除按钮；点删除 → 二次确认（变红）→ 再点删除
  function bindCardDelete() {
    const container = $('view-home');
    if (!container) return;
    let timer = null, pressX = 0, pressY = 0;

    container.addEventListener('pointerdown', function (e) {
      const card = e.target.closest('.cat-card');
      if (!card || !isReorderableCard(card)) return;
      if (e.target.closest('.cc-handle')) return;   // 手柄是拖拽，不是删除
      pressX = e.clientX; pressY = e.clientY;
      timer = setTimeout(function () {
        timer = null;
        hideAllDelete();
        card.classList.add('del-mode');
      }, 550);
    });
    container.addEventListener('pointermove', function (e) {
      if (!timer) return;
      if (Math.abs(e.clientX - pressX) > 10 || Math.abs(e.clientY - pressY) > 10) {
        clearTimeout(timer); timer = null;
      }
    });
    container.addEventListener('pointerup', function () { if (timer) { clearTimeout(timer); timer = null; } });
    container.addEventListener('pointercancel', function () { if (timer) { clearTimeout(timer); timer = null; } });
  }

  function hideAllDelete() {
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
    const cntEl = $('cat-count');
    if (cntEl) cntEl.textContent = currentCategory.title;
    list.innerHTML = skeletonHtml(5);

    let req;
    if (currentCategory.type === 'hot') {
      req = api.hot(200);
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
      tags = raw.filter(function (t) { return t.stationcount > 100; }).slice(0, 16);
    } catch (e) { tags = []; }
    renderSearchChips();
  }

  function renderSearchChips() {
    // 国家 chips
    const countryList = countries.slice(0, 20);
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

  function doSearch() {
    const kw = $('search-input').value.trim();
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
          '<button class="play" data-action="play" aria-label="播放"><svg width="16" height="16"><use href="#i-play"/></svg></button>' +
          '<button class="play ghost" data-action="unfav" aria-label="取消收藏" style="color:var(--red)"><svg width="16" height="16"><use href="#i-heart-fill"/></svg></button>' +
        '</div>';
      }).join('');
    }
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
  function kvRow(k, v, dot) {
    const dotHtml = dot ? '<span class="dot ' + esc(dot) + '"></span>' : '';
    return '<div class="kv-row"><div class="k">' + dotHtml +
      '<span class="txt">' + esc(k) + '</span></div>' +
      '<div class="v">' + esc(v) + '</div></div>';
  }

  function relayUpstreamLabel(relay) {
    if (!relay) return i18n.t('relay.upstream.none');
    if (relay.chain === 'fnmusic-ext') return i18n.t('relay.upstream.ext');
    if (relay.upstream === 'official') return i18n.t('relay.upstream.official');
    return i18n.t('relay.upstream.none');
  }

  function renderStatusData(data) {
    // 电台状态组
    const stats = $('settings-stats');
    if (!data) {
      stats.innerHTML = '<div class="kv-row"><div class="k"><span class="dot off"></span>' +
        '<span class="txt">' + i18n.t('stats.unavailable') + '</span></div></div>';
    } else {
      const s = data;
      const fmt = function (n) { return (n || 0).toLocaleString(); };
      stats.innerHTML =
        kvRow(i18n.t('stats.total'), fmt(s.total), 'total') +
        kvRow(i18n.t('stats.reachable'), fmt(s.reachable), 'ok') +
        kvRow(i18n.t('stats.unstable'), fmt(s.unstable), 'unstable') +
        kvRow(i18n.t('stats.unreachable'), fmt(s.unreachable), 'fail') +
        kvRow(i18n.t('stats.pending'), fmt(s.pending), 'pending');
      if (!s.warmed) {
        stats.innerHTML += '<div class="kv-row"><div class="k">' +
          '<span class="txt" style="color:var(--label-3);font-size:12px">' + i18n.t('stats.warming') + '</span></div></div>';
      }
    }
    // 世界之声中继组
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
      kvRow(i18n.t('relay.switch'), enabled ? i18n.t('relay.synced') : i18n.t('relay.notsynced'), enabled ? 'live' : 'off') +
      kvRow(i18n.t('relay.status'),
        running ? i18n.t('relay.status.running') : i18n.t('relay.status.off'),
        running ? 'live' : 'off') +
      kvRow(i18n.t('relay.mode'), i18n.t(modeKey)) +
      kvRow(i18n.t('relay.upstream'), relayUpstreamLabel(r));
  }

  function renderSettings() {
    // 电台状态 + 中继（异步拉取，先渲染占位）
    $('settings-stats').innerHTML = '<div class="kv-row"><div class="k">' +
      '<span class="txt" style="color:var(--label-3)">' + i18n.t('stats.warming') + '</span></div></div>';
    $('settings-relay').innerHTML = '';
    api.status().then(renderStatusData);
    renderProxyCard();
    api.proxyGet().then(applyProxyState);
    renderManualSettings();
    renderSources();

    // 数据组：收藏/黑名单/历史计数 + 恢复隐藏分类 + 清空历史
    const favN = store.favorites.list().length;
    const blN = store.blacklist.list().length;
    const histN = store.history.list().length;
    const hiddenN = Object.keys(store.hiddenCats.list()).length;
    let dataHtml =
      kvRow(i18n.t('data.favCount'), String(favN)) +
      kvRow(i18n.t('prefs.blacklist'), String(blN)) +
      kvRow(i18n.t('data.histCount'), String(histN));
    if (hiddenN > 0) {
      dataHtml += '<div class="kv-row action" data-action="restore-hidden" role="button">' +
        '<div class="k"><span class="txt">' + i18n.t('home.restoreHidden') + '</span></div>' +
        '<div class="v">' + String(hiddenN) + '</div></div>';
    }
    dataHtml += '<div class="kv-row action" data-action="clear-history" role="button">' +
      '<div class="k"><span class="txt">' + i18n.t('data.clearHistory') + '</span></div></div>';
    $('settings-data').innerHTML = dataHtml;

    // 关于
    $('settings-about').innerHTML =
      '<div class="station"><div class="meta">' +
      '<div class="name">' + i18n.t('settings.about.desc') + '</div>' +
      '<div class="info">' + i18n.t('settings.about.version') + ' 0.0.6</div>' +
      '</div></div>';
  }

  /* ---------- 手动添加（设置页） ---------- */
  function renderManualSettings() {
    const el = $('settings-manual');
    if (!el) return;
    const list = manualStationList();
    let html = '<div class="manual-desc">' + esc(i18n.t('settings.manual.desc')) + '</div>' +
      '<div class="manual-form">' +
        '<input type="text" id="manual-name" class="manual-input" placeholder="' + esc(i18n.t('manual.namePh')) + '" autocomplete="off" />' +
        '<input type="text" id="manual-url" class="manual-input" placeholder="' + esc(i18n.t('manual.urlPh')) + '" spellcheck="false" autocomplete="off" />' +
        '<button class="manual-add-btn" id="manual-add-btn">' + esc(i18n.t('manual.addBtn')) + '</button>' +
      '</div>' +
      '<div class="manual-msg" id="manual-msg"></div>';
    if (!list.length) {
      html += '<div class="manual-empty">' + esc(i18n.t('manual.emptySub')) + '</div>';
    } else {
      html += list.map(function (s) {
        return '<div class="manual-item">' +
          '<div class="mi-meta"><div class="mi-name">' + esc(s.name) + '</div>' +
          '<div class="mi-url">' + esc(s.url) + '</div></div>' +
          '<button class="mi-del" data-action="manual-del" data-uuid="' + esc(s.stationuuid) + '">' + esc(i18n.t('manual.delete')) + '</button>' +
        '</div>';
      }).join('');
    }
    el.innerHTML = html;

    const btn = $('manual-add-btn');
    if (btn) btn.addEventListener('click', function () {
      const name = ($('manual-name').value || '').trim();
      const url = ($('manual-url').value || '').trim();
      const msg = $('manual-msg');
      const fail = function (key) {
        msg.textContent = i18n.t(key);
        msg.className = 'manual-msg err';
      };
      if (!name) { fail('manual.invalidName'); return; }
      if (!/^https?:\/\/.+/i.test(url)) { fail('manual.invalidUrl'); return; }
      if (!store.manual.add(store.manual.make(name, url))) { fail('manual.duplicate'); return; }
      msg.textContent = i18n.t('manual.added');
      msg.className = 'manual-msg ok';
      $('manual-name').value = ''; $('manual-url').value = '';
      renderManualSettings();
      renderHome();
    });
  }

  /* ---------- 电台数据源（设置页） ---------- */
  function renderSources() {
    const el = $('settings-sources');
    if (!el) return;
    el.innerHTML = '<div class="manual-desc">' + esc(i18n.t('settings.sources.desc')) + '</div>' +
      '<div class="sources-list"></div>';
    api.sources().then(function (list) {
      const box = el.querySelector('.sources-list');
      if (!box) return;
      if (!list || !list.length) {
        box.innerHTML = '<div class="kv-row"><div class="k"><span class="txt">—</span></div></div>';
        return;
      }
      box.innerHTML = list.map(function (s) {
        return '<div class="kv-row"><div class="k"><span class="txt mono">' + esc(s) + '</span></div></div>';
      }).join('');
    });
  }

  /* ---------- 科学加速代理 ---------- */
  const PROXY_LS_KEY = 'gr-proxy-url';
  const proxyState = { enabled: false, url: '', busy: false };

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
    $('btn-back').addEventListener('click', function () { switchView('home'); });

    // 主容器（视图内交互）
    $('view-container').addEventListener('click', function (e) {
      // 首页卡片：拖拽手柄不触发点击；删除徽章走二次确认删除
      if (e.target.closest('.cc-handle')) return;
      const delEl = e.target.closest('.cc-del');
      if (delEl) {
        const card = delEl.closest('.cat-card');
        if (card.classList.contains('armed')) {
          doDeleteCard(card);
        } else {
          hideAllDelete();
          card.classList.add('del-mode', 'armed');
        }
        return;
      }
      // 设置页：中继开关
      if (e.target.closest('#relay-switch')) { toggleRelay(); return; }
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
        if (action === 'clear-history') { store.history.clear(); renderHistory(); renderSettings(); return; }
        if (action === 'restore-hidden') { store.hiddenCats.clear(); renderHome(); renderSettings(); return; }
        if (action === 'manual-del') {
          store.manual.remove(actionEl.getAttribute('data-uuid'));
          renderManualSettings();
          renderHome();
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
    $('btn-lang').addEventListener('click', function () {
      store.lang.set(i18n.lang() === 'zh' ? 'en' : 'zh');
      i18n.apply();
      applyAllText();
      updateLangBtn();
    });

    // 迷你播放器条
    $('player-bar').addEventListener('click', function (e) {
      if (e.target.closest('#pb-toggle')) {
        player.toggle();
      } else {
        $('player-sheet').classList.add('open');
      }
    });

    // 播放器卡片：点遮罩关闭 + 左滑收藏 / 右滑退出
    $('player-sheet').addEventListener('click', function (e) {
      if (!e.target.closest('.ps-card')) {
        closeSheet();
      }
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

  function closeSheet() {
    $('player-sheet').classList.remove('open');
  }

  // 播放器卡片手势：左滑收藏+退出 / 右滑拉黑+退出 / 上滑退出 / 下滑下一首
  function bindSheetSwipe() {
    const card = $('ps-card');
    if (!card) return;
    let sx = 0, sy = 0, dx = 0, dy = 0, tracking = false;

    card.addEventListener('touchstart', function (e) {
      if (e.touches.length !== 1) return;
      sx = e.touches[0].clientX; sy = e.touches[0].clientY;
      dx = dy = 0; tracking = true;
    }, { passive: true });

    card.addEventListener('touchmove', function (e) {
      if (!tracking) return;
      dx = e.touches[0].clientX - sx;
      dy = e.touches[0].clientY - sy;
      if (Math.max(Math.abs(dx), Math.abs(dy)) > 8) {
        card.classList.add('dragging');
        // 阻尼跟手位移（横向+纵向）+ 轻微旋转
        const limX = Math.max(-180, Math.min(180, dx * 0.55));
        const limY = Math.max(-120, Math.min(120, dy * 0.55));
        card.style.setProperty('--sw-x', limX.toFixed(1) + 'px');
        card.style.setProperty('--sw-y', limY.toFixed(1) + 'px');
        card.style.setProperty('--sw-r', (dx * 0.02).toFixed(2) + 'deg');
      }
    }, { passive: true });

    card.addEventListener('touchend', function () {
      if (!tracking) return;
      tracking = false;
      card.classList.remove('dragging');
      card.style.removeProperty('--sw-x');
      card.style.removeProperty('--sw-y');
      card.style.removeProperty('--sw-r');
      const ax = Math.abs(dx), ay = Math.abs(dy);
      const st = player.state.current;

      if (ax > 70 && ax > ay * 1.4) {
        if (dx < 0) {
          // 左滑：收藏 + 退出
          if (st && !store.favorites.has(st.stationuuid)) {
            store.favorites.toggle(st);
            const fav = $('ps-fav');
            if (fav) { fav.classList.remove('fav-pop'); void fav.offsetWidth; fav.classList.add('fav-pop'); }
          }
          closeSheet();
          refreshAfterSheetGesture();
        } else {
          // 右滑：拉黑 + 退出
          if (st) store.blacklist.add(st);
          closeSheet();
          refreshAfterSheetGesture();
        }
      } else if (ay > 70 && ay > ax * 1.4) {
        if (dy < 0) {
          closeSheet();   // 上滑：退出
        } else {
          playNext();     // 下滑：下一首（不退出）
        }
      }
      dx = dy = 0;
    });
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

  // 键盘弹出（visualViewport 显著变矮）时隐藏 Dock，避免被顶起
  function bindKeyboardDock() {
    const dock = $('tab-bar');
    if (!dock) return;
    const vv = window.visualViewport;
    if (!vv) return;
    let raf = 0;
    const apply = function () {
      raf = 0;
      const kb = vv.height < window.innerHeight * 0.78;
      dock.classList.toggle('kb-hidden', kb);
    };
    vv.addEventListener('resize', function () {
      if (!raf) raf = requestAnimationFrame(apply);
    });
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
    renderSearchChips();
    if (currentView === 'category' && currentCategory) {
      renderCategory();
    }
    updatePlayerUI();
    updateLangBtn();
    updateThemeIcon();
  }

  /* ---------- 启动 ---------- */
  async function boot() {
    // 恢复主题与语言
    store.applyTheme(store.theme.get());
    i18n.setLang(store.lang.get());
    i18n.apply(document);
    updateThemeIcon();
    updateLangBtn();

    // 恢复音量
    player.setVolume(0.8);

    bindEvents();
    bindReorder();
    bindCardDelete();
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
    player.onChange(updatePlayerUI);
    updatePlayerUI();
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', boot);
  } else {
    boot();
  }
})();
