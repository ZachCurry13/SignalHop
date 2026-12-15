'use strict';
// Core player: talks to the server, plays a channel, shows tuner use and signal.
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
let tunerTotal = 2;   // tuners on the device, from the last status

async function api(path, opts) {
  const r = await fetch(path, opts);
  if (r.status === 401) { location.href = '/login'; throw new Error('Signed out'); }
  const body = r.status === 204 ? {} : await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(body.error || `Server answered ${r.status}`);
  return body;
}

async function postJSON(path, data) {
  const r = await api(path, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(data) });
  if (!path.endsWith('/test')) document.dispatchEvent(new Event('saved')); // Settings shows "Saved" (settings.js)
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
  video.removeAttribute('src');
  video.load();
}

function attach(url) {
  if (window.Hls && Hls.isSupported()) {
    hls = new Hls({ liveSyncDurationCount: 4 }); // 4 s behind the newest chunk: room for a hiccup without a stall
    hls.on(Hls.Events.ERROR, (_, d) => {
      if (d.fatal) reconnect();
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

async function play(num, audioIndex = 0) {
  if (typeof mvActive === 'function' && mvActive()) return mvPick(num); // Multiview: the channel list feeds the tile with sound
  const token = ++playToken;
  if (current && current !== num) previous = current;
  current = num;
  audio = audioIndex;
  localStorage.setItem('signalhop.last', num);
  markCurrent();
  teardownPlayer();
  showOverlay({ spinner: true, hint: 'Tuning channel ' + num + '…' });
  try {
    const pin = sessionStorage.getItem('signalhop.pin') || '';
    const res = await postJSON('/api/play', { session, channel: num, quality, audio, pin });
    if (token !== playToken) { stop(res.session); return; } // user already clicked another channel
    session = res.session;
    tracks = res.tracks || [];
    $('#playing-title').hidden = true;
    renderControls();
    startRewind(res);
    attach(res.playlist);
    setTimeout(() => { if (token === playToken) warmNext(num); }, 15000);
  } catch (e) {
    if (token !== playToken) return;
    stopRewind(); // nothing is playing, so the last channel's rewind bar goes too
    showOverlay({ message: e.message });
    askPin(e, () => play(num));
    if (/busy/i.test(e.message)) { // show who has each tuner, with its Stop or Free button, at once
      toast('busy', 'All tuners are in use: stop one below to watch this channel.', 'warning', ['Try again', () => play(num)]);
      openTuner();
    }
  }
}

// askPin asks for the PIN after a locked channel or recording was refused (lock.go),
// then tries again; the PIN is remembered until this tab closes.
function askPin(e, retry) {
  if (!/locked|wrong PIN/i.test(e.message)) return false;
  const pin = prompt(`${e.message[0].toUpperCase() + e.message.slice(1)}. PIN:`);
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
    if (current) play(current, audio);
  });
}

// signalLevel turns a quality percentage into good / fair / poor.
function signalLevel(q) {
  return q >= 80 ? 'good' : q >= 60 ? 'fair' : 'poor';
}

function showSignal(status) {
  const t = current && session ? (status.tuners || []).find((x) => x.channel === current) : null;
  const pill = $('#sig');
  pill.hidden = !t;
  if (!t) return;
  $('#sig-text').textContent = `Signal ${t.strength}% · Quality ${t.quality}%`;
  pill.className = 'sig ' + signalLevel(t.quality);
  const lit = Math.ceil(t.quality / 25);
  pill.querySelectorAll('.bars i').forEach((bar, i) => bar.classList.toggle('lit', i < lit));
  checkWeak(t);
}

async function pollTuners() {
  const keep = session && video.paused && tv.playlist ? '&paused=' + session : ''; // paused viewers keep their place
  if (document.hidden && !keep) return; // a paused viewer in a background tab still needs its keep-alive
  try {
    const status = await api('/api/status' + (session ? '?me=' + session + keep : ''));
    const { inUse, total } = status;
    tunerTotal = total || tunerTotal;
    badge.textContent = `${inUse}/${total} Tuners In Use`;
    badge.className = 'badge' + (inUse === 0 ? '' : inUse >= total ? ' full' : ' busy');
    showSignal(status);
    renderUsage(status);
    showViewers(status);
    checkVersion(status.version);
    warnRecording(status);
  } catch {
    badge.textContent = 'Tuner offline';
    badge.className = 'badge unknown';
    $('#sig').hidden = true;
  }
}

window.addEventListener('pagehide', () => { // keeps the channel ready briefly (it yields its tuner when needed), unless a TV is casting it
  if (session && !castingNow) navigator.sendBeacon('/api/stop', JSON.stringify({ session, park: true }));
});
document.addEventListener('visibilitychange', pollTuners);

setQuality(quality);
pollTuners();
setInterval(pollTuners, 5000);

// How many SignalHop viewers (this one included) and Plex streams share the channel's tuner.
function showViewers(status) {
  const t = !tv.rec && (status.tuners || []).find((x) => x.channel === current && x.shared);
  $('#viewers').hidden = !t;
  if (t) $('#viewers').textContent = `👁 ${t.shared} watching`;
  const on = !tv.rec && current && (guideData[current] || [])[0];
  scoreWatch(on ? current : '', on && on.title, window.scoreMode);
}
