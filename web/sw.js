'use strict';
// SignalHop's service worker: lets browsers offer "Install app", and keeps a copy of the
// page so the installed app still opens when SignalHop is down (offline.js then offers
// to watch straight from the tuner in VLC). Always network first: the copy is used only
// when SignalHop doesn't answer, so an update shows at once. Live TV, the guide's
// changing parts and everything else that must be fresh are never kept.
let down = 0; // when a page last came from the copy: its files then do too, so all are one version
const PAGE = /^\/(tv|[\w-]+\.(js|css|webmanifest)|(themes|icons|vendor)\/[\w.-]+)?$/; // the page's own files
const CACHE = 'signalhop-page';
const KEEP = ['/api/channels', '/api/tuner']; // the channel list and the tuner's address, for VLC links

function keepable(url) {
  if (url.origin !== location.origin) return false;
  const p = url.pathname;
  return (KEEP.includes(p) && !url.search) || (PAGE.test(p) && p !== '/sw.js');
}

self.addEventListener('install', () => self.skipWaiting());
self.addEventListener('activate', (e) => e.waitUntil(self.clients.claim()));
self.addEventListener('fetch', (e) => {
  if (e.request.method !== 'GET' || !keepable(new URL(e.request.url))) return; // the browser handles it as usual
  e.respondWith(e.request.mode === 'navigate' ? page(e.request) : file(e.request));
});

const copyOf = (req) => caches.match(req, { ignoreSearch: new URL(req.url).pathname === '/' });
async function fresh(req) {
  const res = await fetch(req);
  if (res.ok && !res.redirected) {
    const copy = res.clone();
    caches.open(CACHE).then((c) => c.put(req, copy)).catch(() => {});
  }
  return res;
}

// page waits 4 seconds at most: behind a VPN, a NAS that is off leaves a request hanging for
// minutes. A proxy in front of SignalHop answers with a 5xx error instead.
async function page(req) {
  const net = fresh(req);
  try {
    const res = await Promise.race([net, new Promise((_, late) => setTimeout(late, 4000))]);
    if (res.status < 500) { down = 0; return res; }
  } catch { /* no answer */ }
  const hit = await copyOf(req);
  if (hit) down = Date.now();
  return hit || net;
}

async function file(req) {
  if (Date.now() - down < 30000) return (await copyOf(req)) || fresh(req);
  try { return await fresh(req); } catch { return (await copyOf(req)) || Response.error(); }
}
