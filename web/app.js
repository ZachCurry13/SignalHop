'use strict';
const $ = (s) => document.querySelector(s);
const video = $('#video');
const list = $('#channels');
const badge = $('#tuners');

let session = null;   // this tab's server-side stream id
let current = null;   // GuideNumber now playing
let quality = localStorage.getItem('signalhop.quality') === 'mobile' ? 'mobile' : 'high';
let hls = null;
let playToken = 0;    // ignores answers to clicks the user has since replaced

async function api(path, opts) {
  const r = await fetch(path, opts);
  if (r.status === 401) { location.href = '/login'; throw new Error('Signed out'); }
  const body = r.status === 204 ? {} : await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(body.error || `Server answered ${r.status}`);
  return body;
}

function showOverlay({ spinner = false, hint = '', message = '', warning = false }) {
  $('#spinner').hidden = !spinner;
  $('#hint').hidden = !hint;
  $('#hint').textContent = hint;
  const m = $('#message');
  m.hidden = !message;
  m.textContent = message;
  m.classList.toggle('warning', warning);
  $('#overlay').hidden = !spinner && !hint && !message;
}

function renderChannels(channels) {
  if (!channels.length) {
    list.innerHTML = '<p class="empty">No channels. Run a channel scan on the tuner, then press Refresh.</p>';
    return;
  }
  list.replaceChildren(...channels.map((c) => {
    const b = document.createElement('button');
    b.type = 'button';
    b.className = 'channel';
    b.dataset.num = c.GuideNumber;
    const num = document.createElement('span');
    num.className = 'num';
    num.textContent = c.GuideNumber;
    const name = document.createElement('span');
    name.className = 'name';
    name.textContent = c.GuideName;
    b.append(num, name);
    b.addEventListener('click', () => play(c.GuideNumber));
    return b;
  }));
  markCurrent();
}

function markCurrent() {
  for (const b of list.querySelectorAll('.channel')) {
    b.setAttribute('aria-current', b.dataset.num === current ? 'true' : 'false');
  }
}

async function loadChannels(refresh) {
  try {
    const res = await api('/api/channels' + (refresh ? '?refresh=1' : ''));
    renderChannels(res.channels || []);
    if (res.warning) showOverlay({ message: res.warning, warning: true });
  } catch (e) {
    list.innerHTML = '';
    const p = document.createElement('p');
    p.className = 'empty';
    p.textContent = 'Could not load channels: ' + e.message;
    list.append(p);
    if (/No HDHomeRun found/i.test(e.message)) openTuner();
  }
}

function teardownPlayer() {
  if (hls) { hls.destroy(); hls = null; }
  video.removeAttribute('src');
  video.load();
}

function attach(url) {
  if (window.Hls && Hls.isSupported()) {
    hls = new Hls({ liveSyncDurationCount: 3 });
    hls.on(Hls.Events.ERROR, (_, d) => {
      if (d.fatal) showOverlay({ message: 'Playback stopped. Pick the channel again to restart.' });
    });
    hls.loadSource(url);
    hls.attachMedia(video);
  } else if (video.canPlayType('application/vnd.apple.mpegurl')) {
    video.src = url; // Safari plays HLS natively
  } else {
    showOverlay({ message: 'This browser cannot play live streams.' });
    return;
  }
  video.play().catch(() => showOverlay({ hint: 'Press play to start.' }));
}

async function play(num) {
  const token = ++playToken;
  current = num;
  markCurrent();
  teardownPlayer();
  showOverlay({ spinner: true, hint: 'Tuning channel ' + num + '…' });
  try {
    const res = await api('/api/play', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ session, channel: num, quality }),
    });
    if (token !== playToken) { stop(res.session); return; } // user already clicked another channel
    session = res.session;
    attach(res.playlist);
  } catch (e) {
    if (token === playToken) showOverlay({ message: e.message });
  }
}

function stop(id) {
  if (id) navigator.sendBeacon('/api/stop', JSON.stringify({ session: id }));
}

video.addEventListener('playing', () => showOverlay({}));

function setQuality(q) {
  quality = q;
  localStorage.setItem('signalhop.quality', q);
  for (const b of document.querySelectorAll('.toggle button')) {
    b.setAttribute('aria-pressed', b.dataset.quality === q ? 'true' : 'false');
  }
}
for (const b of document.querySelectorAll('.toggle button')) {
  b.addEventListener('click', () => {
    if (b.dataset.quality === quality) return;
    setQuality(b.dataset.quality);
    if (current) play(current);
  });
}

async function pollTuners() {
  if (document.hidden) return;
  try {
    const { inUse, total } = await api('/api/status');
    badge.textContent = `${inUse}/${total} Tuners In Use`;
    badge.className = 'badge' + (inUse === 0 ? '' : inUse >= total ? ' full' : ' busy');
  } catch {
    badge.textContent = 'Tuner offline';
    badge.className = 'badge unknown';
  }
}

$('#refresh').addEventListener('click', () => loadChannels(true));
window.addEventListener('pagehide', () => stop(session)); // frees the tuner right away
document.addEventListener('visibilitychange', pollTuners);

setQuality(quality);
loadChannels(false);
pollTuners();
setInterval(pollTuners, 5000);
