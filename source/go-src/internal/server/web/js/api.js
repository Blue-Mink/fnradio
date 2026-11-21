/* api.js — radio-browser API 封装。
 *
 * 部署形态：走飞牛网关 sidecar 注入的 /rb/ 中转（nginx 代理到 de1，10 分钟缓存）
 * 与 /imgproxy/ 图片中转（30 天磁盘缓存）。本地预览（file:// 或纯 http）无这些
 * location，自动回退直连 radio-browser 官方镜像 + 原样 favicon。
 */
(function (global) {
  'use strict';

  // 网关前缀：从自身脚本路径推导（/app/fnradio/js/api.js → /app/fnradio）。
  // 根路径直连（/js/api.js）时为空，/rb、/imgproxy 保持绝对路径语义；本地预览同样为空。
  function basePrefix() {
    try {
      var s = document.currentScript;
      if (s && s.src) {
        var p = new URL(s.src, location.href).pathname;
        var m = p.match(/^(.*)\/js\/api\.js$/);
        if (m) return (m[1] === '' || m[1] === '/') ? '' : m[1];
      }
    } catch (e) {}
    return '';
  }
  var BP = basePrefix();

  const MIRRORS = [
    'https://de1.api.radio-browser.info',
    'https://us1.api.radio-browser.info',
    'https://nl1.api.radio-browser.info',
    'https://fr1.api.radio-browser.info',
    'https://at1.api.radio-browser.info',
  ];

  const FLAG_CDN = 'https://cdn.jsdelivr.net/gh/hatscripts/circle-flags/flags';

  const state = {
    mode: 'relay',      // 'relay' = 走 /rb 中转；'direct' = 直连镜像
    base: BP + '/rb',        // relay 时的 API 前缀
    directBase: MIRRORS[0],
    imgProxy: BP + '/imgproxy', // relay 时图片走 /imgproxy/<encodeURIComponent(url)>
    directOk: new Set(),
    warmed: false,
  };

  /* ---------- 基地址解析 ---------- */
  async function probeRelay() {
    // 探测 /rb 是否可用（部署环境有 nginx location，本地预览会 404/报错）
    try {
      const r = await fetch(state.base + '/json/stats', { method: 'GET', signal: abortTimeout(2500) });
      if (r.ok) { state.mode = 'relay'; return true; }
    } catch (e) {}
    return false;
  }

  function abortTimeout(ms) {
    const c = new AbortController();
    setTimeout(function () { c.abort(); }, ms);
    return c.signal;
  }

  /* ---------- 直连镜像探测（并行竞速，最快可达者胜出） ---------- */
  async function probeDirect() {
    const tries = MIRRORS.map(function (m) {
      return fetch(m + '/json/stations/topvote/1', { method: 'GET', signal: abortTimeout(3000) })
        .then(function (r) { if (!r.ok) throw new Error('http ' + r.status); return m; });
    });
    try {
      state.directBase = await Promise.any(tries);
      state.directOk.add(state.directBase);
      state.mode = 'direct';
      return true;
    } catch (e) {
      return false;
    }
  }

  async function init() {
    if (!(await probeRelay())) {
      await probeDirect();
    }
    state.warmed = true;
    return state.mode;
  }

  /* ---------- 请求封装 ---------- */
  function buildUrl(path, params) {
    const base = state.mode === 'relay' ? state.base : state.directBase;
    let url = base + path;
    if (params) {
      const q = Object.keys(params)
        .filter(function (k) { return params[k] !== undefined && params[k] !== null && params[k] !== ''; })
        .map(function (k) { return encodeURIComponent(k) + '=' + encodeURIComponent(params[k]); })
        .join('&');
      if (q) url += '?' + q;
    }
    return url;
  }

  async function get(path, params) {
    const url = buildUrl(path, params);
    const resp = await fetch(url, {
      method: 'GET',
      headers: { 'Accept': 'application/json' },
    });
    if (!resp.ok) throw new Error('HTTP ' + resp.status + ' ' + url);
    return resp.json();
  }

  // 带镜像回退的请求（direct 模式下逐个镜像重试）
  async function getWithFallback(path, params) {
    if (state.mode === 'relay') return get(path, params);
    const bases = [state.directBase].concat(MIRRORS.filter(function (m) { return m !== state.directBase; }));
    let lastErr = null;
    for (const b of bases) {
      try {
        state.directBase = b;
        const data = await get(path, params);
        state.directOk.add(b);
        return data;
      } catch (e) {
        lastErr = e;
        state.directBase = bases[0]; // 失败恢复首选，下轮再试其它镜像
      }
    }
    throw lastErr || new Error('all mirrors failed');
  }

  /* ---------- 业务接口 ---------- */
  const api = {
    init: init,
    mode: function () { return state.mode; },

    search: function (params) {
      const p = Object.assign({ limit: 50, hidebroken: true }, params);
      return getWithFallback('/json/stations/search', p);
    },

    hot: function (limit) {
      // 热门 = 点击量倒序（与旧前端口径一致）
      return getWithFallback('/json/stations/search', {
        order: 'clickcount', reverse: true, limit: limit || 50, hidebroken: true,
      });
    },

    random: function (limit) {
      return getWithFallback('/json/stations/search', { order: 'random', limit: limit || 50, hidebroken: true });
    },

    countries: function () { return getWithFallback('/json/countries'); },
    languages: function () { return getWithFallback('/json/languages'); },
    tags: function () { return getWithFallback('/json/tags'); },

    click: function (uuid) {
      // 点击计数，失败静默
      return get('/json/url/' + uuid).catch(function () {});
    },

    // 首页分组分类：宿主中继 /gr-cats 返回 {genres,decades,countries,languages}。
    // 失败返回 null（前端回退为空分类，仅随机/热门卡可用）。
    categories: async function () {
      try {
        const r = await fetch(BP + '/gr-cats', { method: 'GET', cache: 'no-store', signal: abortTimeout(6000) });
        if (!r.ok) return null;
        const data = await r.json();
        return (data && typeof data === 'object') ? data : null;
      } catch (e) { return null; }
    },

    // 电台数据源地址清单：宿主 /gr-sources 返回 {sources:[...]}。
    sources: async function () {
      try {
        const r = await fetch(BP + '/gr-sources', { method: 'GET', cache: 'no-store', signal: abortTimeout(4000) });
        if (!r.ok) return null;
        const data = await r.json();
        return {
          sources: (data && Array.isArray(data.sources)) ? data.sources : [],
          cnSources: (data && Array.isArray(data.cn_sources)) ? data.cn_sources : [],
          origin: (data && data.origin) ? data.origin : '',
        };
      } catch (e) { return { sources: [], cnSources: [], origin: '' }; }
    },

    // 版本 / 更新日志 / 使用说明：宿主 /gr-version（在线 version.json）。
    version: async function () {
      try {
        const r = await fetch(BP + '/gr-version', { method: 'GET', cache: 'no-store', signal: abortTimeout(5000) });
        if (!r.ok) return null;
        return await r.json();
      } catch (e) { return null; }
    },

    // 中国电台：分组元数据（counts/order）与按组电台列表。失败返回 null/[]（首页隐藏该分组）。
    cnMeta: async function () {
      try {
        const r = await fetch(BP + '/gr-cn?counts=1', { method: 'GET', cache: 'no-store', signal: abortTimeout(5000) });
        if (!r.ok) return null;
        const d = await r.json();
        return (d && d.counts) ? d : null;
      } catch (e) { return null; }
    },
    cnStations: async function (group, limit) {
      try {
        const q = 'group=' + encodeURIComponent(group || '') + (limit ? '&limit=' + limit : '');
        const r = await fetch(BP + '/gr-cn?' + q, { method: 'GET', cache: 'no-store', signal: abortTimeout(15000) });
        if (!r.ok) return [];
        const d = await r.json();
        return Array.isArray(d) ? d : [];
      } catch (e) { return []; }
    },

    // 中继状态（设置页）：宿主 radio_relay 每 30s 落盘、nginx /gr-status 吐出。
    // 失败返回 null（前端显示「状态不可用」），不抛错。
    status: async function () {
      try {
        const r = await fetch(BP + '/gr-status', {
          method: 'GET',
          cache: 'no-store',
          signal: abortTimeout(4000),
        });
        if (!r.ok) return null;
        const data = await r.json();
        return (data && typeof data === 'object') ? data : null;
      } catch (e) {
        return null;
      }
    },

    // 批量连通状态（列表圆点）：POST {urls:[...]} → {host: ok|unstable|fail|pending}。
    // 失败返回 null（圆点保持待检测灰点），不抛错。
    connStatuses: async function (urls) {
      try {
        const r = await fetch(BP + '/gr-conn', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ urls: urls }),
          signal: abortTimeout(15000),
        });
        if (!r.ok) return null;
        const data = await r.json();
        return (data && typeof data === 'object' && !data.error) ? data : null;
      } catch (e) { return null; }
    },

    // 手动刷新连通性：清空缓存并全量重测（异步，立即返回）。
    connRefresh: async function () {
      try {
        const r = await fetch(BP + '/gr-conn/refresh', { method: 'POST', signal: abortTimeout(6000) });
        if (!r.ok) return { ok: false };
        return await r.json();
      } catch (e) { return { ok: false }; }
    },
    // 自动监测开关：GET 查状态，POST 设置。
    connAutoSet: async function (enabled) {
      try {
        const r = await fetch(BP + '/gr-conn/auto', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ enabled: !!enabled }),
          signal: abortTimeout(6000),
        });
        return await r.json();
      } catch (e) { return { ok: false, error: String(e && e.message || e) }; }
    },

    // 科学加速代理：查询 / 配置 / 测试（失败返回 {ok:false,error}）。
    proxyGet: async function () {
      try {
        const r = await fetch(BP + '/gr-proxy', { method: 'GET', cache: 'no-store', signal: abortTimeout(4000) });
        if (!r.ok) return null;
        return await r.json();
      } catch (e) { return null; }
    },
    proxySet: async function (url, enabled) {
      try {
        const r = await fetch(BP + '/gr-proxy', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ url: url, enabled: enabled }),
          signal: abortTimeout(8000),
        });
        return await r.json();
      } catch (e) { return { ok: false, error: String(e && e.message || e) }; }
    },
    proxyTest: async function (url) {
      try {
        const r = await fetch(BP + '/gr-proxy/test', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ url: url }),
          signal: abortTimeout(12000),
        });
        return await r.json();
      } catch (e) { return { ok: false, error: String(e && e.message || e) }; }
    },

    // 中继开关（同步到飞牛音乐）：查询 / 开关。
    relayGet: async function () {
      try {
        const r = await fetch(BP + '/gr-relay', { method: 'GET', cache: 'no-store', signal: abortTimeout(4000) });
        if (!r.ok) return null;
        return await r.json();
      } catch (e) { return null; }
    },
    relaySet: async function (enabled) {
      try {
        const r = await fetch(BP + '/gr-relay', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ enabled: !!enabled }),
          signal: abortTimeout(8000),
        });
        return await r.json();
      } catch (e) { return { ok: false, error: String(e && e.message || e) }; }
    },
  };

  /* ---------- 图片 URL ---------- */
  function coverUrl(station) {
    const fav = station && station.favicon;
    if (!fav) return null;
    if (state.mode === 'relay') {
      return state.imgProxy + '/' + encodeURIComponent(fav);
    }
    return fav; // direct：原样（img 不受 CORS 限制）
  }

  api.defaultCoverUrl = BP + '/gr-default-cover.png';
  global.api = api;
  global.coverUrl = coverUrl;
  global.flagUrl = function (code) {
    const url = FLAG_CDN + '/' + String(code || '').toLowerCase() + '.svg';
    if (state.mode === 'relay') return state.imgProxy + '/' + encodeURIComponent(url);
    return url;
  };
})(window);
