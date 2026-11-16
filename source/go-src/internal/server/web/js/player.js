/* player.js — 音频播放器（HTMLAudioElement + MediaSession）。
 * 直播流客户端直连 station.url_resolved。状态变化通过 onChange 回调通知 UI。
 */
(function (global) {
  'use strict';

  const audio = new Audio();
  audio.preload = 'none';
  let hls = null;   // hls.js 实例（m3u8 流用，切换电台时销毁）

  const state = {
    current: null,     // 当前电台（RadioStation）
    playing: false,
    loading: false,
    error: false,
    volume: 0.8,
    muted: false,
  };

  const listeners = [];

  function emit() {
    listeners.forEach(function (fn) { try { fn(state); } catch (e) {} });
  }

  audio.volume = state.volume;

  function setVolume(v) {
    state.volume = Math.max(0, Math.min(1, v));
    audio.volume = state.volume;
    state.muted = state.volume === 0;
    emit();
  }

  function play(station) {
    if (!station) return;
    const url = station.url_resolved || station.url;
    if (!url) { state.error = true; state.current = station; emit(); return; }

    const sameStation = state.current && state.current.stationuuid === station.stationuuid;

    if (sameStation) {
      // 同一电台：切换播放/暂停
      toggle();
      return;
    }

    state.current = station;
    state.loading = true;
    state.error = false;
    state.playing = false;
    emit();

    // HLS（m3u8）：Safari 原生支持；其它浏览器用 hls.js（MIME 判定更可靠）
    const isHls = /\.m3u8(\?|$)/i.test(url) && !(audio.canPlayType('application/vnd.apple.mpegurl'));
    if (isHls && typeof Hls !== 'undefined' && Hls.isSupported()) {
      if (hls) { try { hls.destroy(); } catch (e) {} hls = null; }
      hls = new Hls({ lowLatencyMode: false, enableWorker: true });
      hls.loadSource(url);
      hls.attachMedia(audio);
      hls.on(Hls.Events.ERROR, function (evt, data) {
        if (data && data.fatal) {
          try { hls.destroy(); } catch (e) {}
          hls = null;
          state.loading = false;
          state.error = true;
          emit();
        }
      });
      const p2 = audio.play();
      if (p2 && p2.catch) { p2.catch(function () { state.loading = false; state.error = true; emit(); }); }
      return;
    }
    if (hls) { try { hls.destroy(); } catch (e) {} hls = null; }
    audio.src = url;
    audio.load();
    const p = audio.play();
    if (p && p.catch) {
      p.catch(function () { state.loading = false; state.error = true; emit(); });
    }
  }

  function toggle() {
    if (!state.current) return;
    if (state.playing) {
      audio.pause();
    } else {
      state.loading = true;
      state.error = false;
      emit();
      const p = audio.play();
      if (p && p.catch) p.catch(function () { state.loading = false; state.error = true; emit(); });
    }
  }

  function stop() {
    audio.pause();
    audio.removeAttribute('src');
    audio.load();
    state.current = null;
    state.playing = false;
    state.loading = false;
    state.error = false;
    emit();
  }

  // 音频事件 → 状态
  audio.addEventListener('playing', function () { state.playing = true; state.loading = false; state.error = false; emit(); });
  audio.addEventListener('pause', function () { state.playing = false; state.loading = false; emit(); });
  audio.addEventListener('waiting', function () { state.loading = true; emit(); });
  audio.addEventListener('error', function () {
    if (!state.current) return;
    state.loading = false; state.playing = false; state.error = true; emit();
  });

  /* ---------- MediaSession（锁屏/媒体中心控制） ---------- */
  function setupMediaSession(station) {
    if (!('mediaSession' in navigator)) return;
    try {
      navigator.mediaSession.metadata = new MediaMetadata({
        title: station.name || '世界之声',
        artist: [station.country, station.language, station.codec].filter(Boolean).join(' · ') || '电台',
        album: '世界之声',
        artwork: station.favicon ? [{ src: coverUrl(station), sizes: '512x512', type: 'image/png' }] : [],
      });
      navigator.mediaSession.setActionHandler('play', function () { toggle(); });
      navigator.mediaSession.setActionHandler('pause', function () { toggle(); });
      navigator.mediaSession.setActionHandler('stop', function () { stop(); });
    } catch (e) {}
  }

  // 状态变化时更新 MediaSession 播放状态
  const origEmit = emit;
  emit = function () {
    if ('mediaSession' in navigator && state.current) {
      setupMediaSession(state.current);
      try { navigator.mediaSession.playbackState = state.playing ? 'playing' : 'paused'; } catch (e) {}
    }
    origEmit();
  };

  const player = {
    state: state,
    play: play,
    toggle: toggle,
    stop: stop,
    setVolume: setVolume,
    onChange: function (fn) { listeners.push(fn); return function () {
      const i = listeners.indexOf(fn); if (i >= 0) listeners.splice(i, 1);
    }; },
    isFav: function (station) { return station ? store.favorites.has(station.stationuuid) : false; },
  };

  global.player = player;
})(window);
