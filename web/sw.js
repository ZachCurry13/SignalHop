'use strict';
// SignalHop's service worker: present so browsers offer "Install app". It caches
// nothing: live TV and the guide must always come from the server.
self.addEventListener('fetch', () => {});
