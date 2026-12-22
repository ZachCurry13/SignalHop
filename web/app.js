'use strict';
// Core player: talks to the server and plays a channel. status.js shows tuner use and signal.
const $ = (s) => document.querySelector(s);
const video = $('#video');
const badge = $('#tuners');

let session = null;   // this tab's server-side stream id (video or antenna)
let current = null;   // GuideNumber now playing
let previous = null;  // channel watched before this one
let audio = 0;        // chosen audio track of the current channel
let tracks = [];      // audio tracks of the current channel
let quality = ['mobile', 'audio'].includes(localStorage.getItem('signalhop.quality')) ? localStorage.getItem('signalhop.quality') : 'high';
let hls = null;
let playToken = 0;    // ignores answers to clicks the user has since replaced
let replay = null;    // starts what was last picked again: after a drop, or at another quality
let reconnects = 0;   // tries since a stream dropped (extras.js); 0 once video plays or something is picked
let gaveUp = false;   // out of tries: offline.js tries again when SignalHop answers after being away
let tunerTotal = 2;   // tuners on the device, from the last status

async function api(path, opts) {
  const away = () => Object.assign(new Error('SignalHop is not answering'), { offline: true });
  let r;
  try { r = await fetch(path, opts); } catch { throw away(); }
  if (r.status === 401) { location.href = '/login'; throw new Error('Signed out'); }
  const body = r.status === 204 ? {} : await r.json().catch(() => ({}));
  if (r.status >= 500 && !body.error) throw away(); // a proxy in front of it says so
  if (!r.ok) throw new Error(body.error || `Server answered ${r.status}`);
  return body;
}

// Requests that change a setting: Settings shows "Saved" after these (settings.js), not after every request.
const SAVES = /^\/api\/(display|encoder|lock|profiles|iptv|ai|tuner|outside\/(library|alerts)|dvr\/(settings|folders))$/;
async function postJSON(path, data) {
  const r = await api(path, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(data) });
  if (SAVES.test(path)) document.dispatchEvent(new Event('saved'));
  return r;
}
// onPage runs fn each time that Settings page opens (settings.js), to show fresh values.
const onPage = (name, fn) => document.addEventListener('setpage', (e) => { if (e.detail === name) fn(); });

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

function teardownPlayer() {
  if (hls) { hls.destroy(); hls = null; }
  tv.pausedAt = 0; // a pause belongs to the picture that is gone
  video.removeAttribute('src');
  video.load();
}

function attach(url) {
  if (window.Hls && Hls.isSupported()) {
    hls = new Hls({ liveSyncDurationCount: OFFERED }); // the first chunk offered: where rewind.js counts on, with room for a hiccup
    hls.on(Hls.Events.ERROR, (_, d) => {
      if (d.fatal) reconnect();
    });
    hls.on(Hls.Events.FRAG_CHANGED, (_, d) => onChunk(d.frag));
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

// picked notes what is starting now. Its token tells later answers from this one's.
function picked(again) {
  replay = again;
  reconnects = 0;
  gaveUp = false;
  return ++playToken;
}

// halt ends what is playing, or still being opened.
function halt() {
  playToken++;
  teardownPlayer();
  stopRewind();
  stop(session);
  current = session = replay = null;
  showOverlay({ hint: 'Pick a channel to start watching.' });
}

// openStream asks for a channel or recording. The stream shown so far goes along to be put
// away, and only once: a second quick pick would put away what the first was given back.
// The viewer's name lets a newer pick end one that is still opening (stream_ctl.go).
const newViewer = () => Math.random().toString(36).slice(2);
const viewer = newViewer();
function openStream(what) {
  const old = session;
  session = null;
  return postJSON('/api/play', { viewer, session: old, quality, audio: 0, pin: sessionStorage.getItem('signalhop.pin') || '', ...what });
}

async function play(num, audioIndex = 0) {
  if (typeof mvActive === 'function' && mvActive()) return mvPick(num); // Multiview: the channel list feeds the tile with sound
  const token = picked(() => play(num, audioIndex));
  if (current && current !== num) previous = current;
  current = num;
  audio = audioIndex;
  localStorage.setItem('signalhop.last', num);
  markCurrent();
  teardownPlayer();
  showOverlay({ spinner: true, hint: 'Tuning channel ' + num + '…' });
  try {
    const res = await openStream({ channel: num, audio });
    if (token !== playToken) { stop(res.session); return; } // user already clicked another channel
    session = res.session;
    tracks = res.tracks || [];
    $('#playing-title').hidden = true;
    renderControls();
    startRewind(res);
    attach(res.playlist);
    setTimeout(() => { if (token === playToken) warmNext(num); }, 15000);
  } catch (e) {
    if (token === playToken) playFailed(e);
  }
}

// playFailed says why nothing plays. When SignalHop is away (a restart, an update) or the
// stream dropped a moment ago, it is tried again first.
function playFailed(e) {
  const busy = /^all tuners are busy/i.test(e.message);
  if (e.offline || (reconnects && !busy && !/locked|PIN/.test(e.message))) { reconnect(e.message); return; }
  stopRewind(); // nothing is playing, so the last one's rewind bar goes too
  showOverlay({ message: e.message });
  askPin(e, () => replay());
  if (busy) { // show who has each tuner, with its Stop or Free button, at once
    toast('busy', 'All tuners are in use: stop one below to watch this channel.', 'warning', ['Try again', () => replay && replay()]);
    openTuner();
  }
}

// askPin asks for the PIN after a locked channel or recording was refused (lock.go),
// then tries again; the PIN is remembered until this tab closes.
function askPin(e, retry) {
  if (!/locked|wrong PIN/i.test(e.message)) return false;
  const pin = prompt(e.message);
  if (pin) { sessionStorage.setItem('signalhop.pin', pin); retry(); }
  return true;
}

function stop(id) {
  if (id) navigator.sendBeacon('/api/stop', JSON.stringify({ session: id }));
}

video.addEventListener('playing', () => showOverlay({}));

function setQuality(q) {
  quality = q;
  localStorage.setItem('signalhop.quality', q);
  $('#stage').classList.toggle('audio-only', q === 'audio');
  for (const b of document.querySelectorAll('.toggle button')) {
    b.setAttribute('aria-pressed', b.dataset.quality === q ? 'true' : 'false');
  }
}
for (const b of document.querySelectorAll('.toggle button')) {
  b.addEventListener('click', () => {
    if (b.dataset.quality === quality) return;
    setQuality(b.dataset.quality);
    if (replay) replay();
  });
}

window.addEventListener('pagehide', () => { // keeps the channel ready briefly (it yields its tuner when needed), unless a TV is casting it
  if (session && !castingNow) navigator.sendBeacon('/api/stop', JSON.stringify({ session, park: true }));
});

setQuality(quality);
