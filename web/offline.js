'use strict';
// When SignalHop stops answering (the server is down), phones can still watch: the
// HDHomeRun sends each channel itself at http://<tuner>:5004/auto/v<number>. Browsers
// can't play that broadcast format, so this offers VLC, which can.
let tunerHost = '';
api('/api/tuner').then((t) => { tunerHost = t.current ? t.current.host : ''; }).catch(() => {});

function vlcLink(num) {
  const src = `http://${tunerHost.includes(':') ? tunerHost.replace(/:\d+$/, '') : tunerHost}:5004/auto/v${num}`;
  if (/Android/i.test(navigator.userAgent)) return `intent://${src.slice(7)}#Intent;scheme=http;package=org.videolan.vlc;type=video/*;end`;
  if (/iPhone|iPad/i.test(navigator.userAgent)) return 'vlc-x-callback://x-callback-url/stream?url=' + encodeURIComponent(src);
  return src; // computers: open it in VLC (Media → Open Network Stream)
}

function showOffline(down) {
  const box = $('#offline');
  if (!down) { box.hidden = true; return; }
  if (!box.hidden) return;
  const list = el('div', 'offline-list', '');
  if (tunerHost && channels.length) {
    list.append(...channels.filter((c) => !hidden.has(c.GuideNumber)).map((c) => {
      const a = el('a', 'chip', `${c.GuideNumber} ${c.GuideName}`);
      a.href = vlcLink(c.GuideNumber);
      return a;
    }));
  }
  box.replaceChildren(el('b', '', 'SignalHop isn\'t answering.'),
    el('p', '', tunerHost && channels.length
      ? 'Watch straight from the tuner in the VLC app instead (free; it plays this broadcast format). Recordings, the guide and rewind come back with SignalHop.'
      : 'Its saved channel list or tuner address is missing on this device, so there is nothing to offer. Open SignalHop once while it works.'), list);
  box.hidden = false;
}

// No answer twice in a row, 2 seconds apart, means SignalHop is down: one miss can be a phone
// waking up. A proxy in front of it then answers with a 5xx error.
let misses = 0;
async function checkServer() {
  const cut = new AbortController();
  const timer = setTimeout(() => cut.abort(), 5000);
  const up = await fetch('/healthz', { cache: 'no-store', signal: cut.signal }).then((r) => r.status < 500, () => false);
  clearTimeout(timer);
  if (!up) {
    if (++misses === 1) setTimeout(checkServer, 2000); else showOffline(true);
    return;
  }
  if (misses && gaveUp && replay) { gaveUp = false; reconnects = 0; replay(); } // it is back: carry on
  misses = 0;
  showOffline(false);
}
checkServer(); // the page may have opened from its copy (sw.js)
setInterval(checkServer, 10000);
addEventListener('online', checkServer);
