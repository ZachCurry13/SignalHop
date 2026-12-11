'use strict';
// SignalHop's service worker: lets browsers offer "Install app", and keeps a copy of the
// page so the installed app still opens when SignalHop is down (offline.js then offers
// to watch straight from the tuner in VLC). Always network first: the copy is used only
// when SignalHop doesn't answer, so an update shows at once. Live TV, the guide's
// changing parts and everything else that must be fresh are never kept.
const CACHE = 'signalhop-page';
const KEEP = ['/api/channels', '/api/tuner']; // the channel list and the tuner's address, for VLC links

function keepable(url) {
  if (url.origin !== location.origin) return false;
  const p = url.pathname;
  if (KEEP.includes(p) && !url.search) return true;
  return !p.startsWith('/api/') && !p.startsWith('/hls/') && !p.startsWith('/rec/') && p !== '/sw.js' && p !== '/login';
}

self.addEventListener('install', () => self.skipWaiting());
self.addEventListener('activate', (e) => e.waitUntil(self.clients.claim()));
self.addEventListener('fetch', (e) => {
  const url = new URL(e.request.url);
  if (e.request.method !== 'GET' || !keepable(url)) return; // the browser handles it as usual
  e.respondWith(fetch(e.request).then((res) => {
    if (res.ok && !res.redirected) {
      const copy = res.clone();
      caches.open(CACHE).then((c) => c.put(e.request, copy)).catch(() => {});
    }
    return res;
  }).catch(() => caches.match(e.request, { ignoreSearch: url.pathname === '/' }).then((hit) => hit || Response.error())));
});
