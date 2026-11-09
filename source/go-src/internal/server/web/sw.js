/* fnradio 新前端（原生三件套）的 SW 清理脚本
 * 取代旧 Vue + Workbox 的 sw.js：升级时清空旧缓存并注销 SW，
 * 避免旧 SW 的 NavigationRoute 把已缓存旧 index.html 回给老用户。
 */
self.addEventListener('install', function () { self.skipWaiting(); });
self.addEventListener('activate', function (ev) {
  ev.waitUntil((async function () {
    try {
      var keys = await caches.keys();
      await Promise.all(keys.map(function (k) { return caches.delete(k); }));
    } catch (e) {}
    try { await self.clients.claim(); } catch (e) {}
    try { await self.registration.unregister(); } catch (e) {}
  })());
});
