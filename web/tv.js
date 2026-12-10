'use strict';
// TV remote mode. Written for old TV browsers (webOS 4 has Chrome 53): no async/await,
// no object spread, no optional chaining, no Element.append. Check before using anything newer.
var $ = function (id) { return document.getElementById(id); };
var video = $('video');
var channels = [], guide = {}, session = null, current = null, hls = null;
var zone = 'list', at = 0, view = 'channels', digits = '', digitTimer = null, osdTimer = null;
var favs = JSON.parse(localStorage.getItem('signalhop.favs') || '[]');
var hiddenChs = JSON.parse(localStorage.getItem('signalhop.hidden') || '[]');

function api(path, body) {
  var opts = body ? { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body), credentials: 'same-origin' } : { credentials: 'same-origin' };
  return fetch(path, opts).then(function (r) {
    if (r.status === 401) { location.href = '/login?next=/tv'; throw new Error('Signed out'); }
    return r.json().catch(function () { return {}; }).then(function (j) {
      if (!r.ok) throw new Error(j.error || 'Server answered ' + r.status);
      return j;
    });
  });
}

function clock(unix) { return new Date(unix * 1000).toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' }); }
function nowLine(num) {
  var g = guide[num] || [];
  return g[0] ? g[0].title + ' · until ' + clock(g[0].end) + (g[1] ? ' · then ' + g[1].title : '') : '';
}
function osd(text, stay) {
  $('osd').textContent = text;
  clearTimeout(osdTimer);
  if (!stay) osdTimer = setTimeout(function () { $('osd').textContent = ''; }, 5000);
}

// --- the list: channels (favorites first) or recordings ---
function item(title, sub, onPick, on) {
  var b = document.createElement('button');
  b.type = 'button';
  b.className = 'ch' + (on ? ' on' : '');
  b.textContent = title;
  var s = document.createElement('small');
  s.textContent = sub;
  b.appendChild(s);
  b.addEventListener('click', onPick);
  return b;
}
function group(text) { var p = document.createElement('p'); p.className = 'group'; p.textContent = text; return p; }
function shown() {
  var vis = channels.filter(function (c) { return hiddenChs.indexOf(c.GuideNumber) < 0; });
  var f = vis.filter(function (c) { return favs.indexOf(c.GuideNumber) >= 0; });
  return f.concat(vis.filter(function (c) { return favs.indexOf(c.GuideNumber) < 0; }));
}
function renderChannels() {
  var list = $('list');
  list.innerHTML = '';
  var all = shown();
  all.forEach(function (c, i) {
    if (i === 0 && favs.indexOf(c.GuideNumber) >= 0) list.appendChild(group('Favorites'));
    if (i > 0 && favs.indexOf(all[i - 1].GuideNumber) >= 0 && favs.indexOf(c.GuideNumber) < 0) list.appendChild(group('All channels'));
    list.appendChild(item(c.GuideNumber + '  ' + c.GuideName, nowLine(c.GuideNumber) || ' ', function () { play(c.GuideNumber); }, c.GuideNumber === current));
  });
  if (!all.length) list.innerHTML = '<p class="hint">No channels. Run a channel scan from the full page.</p>';
  mark();
}
function renderRecordings() {
  api('/api/dvr').then(function (d) {
    var list = $('list');
    list.innerHTML = '';
    list.appendChild(group('Recordings · Back returns to channels'));
    var done = (d.jobs || []).filter(function (j) { return j.status === 'done'; }).reverse();
    done.forEach(function (j) {
      var when = new Date(j.start * 1000).toLocaleString([], { weekday: 'short', month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' });
      list.appendChild(item(j.title + (j.episodeNumber ? ' · ' + j.episodeNumber : ''), when + (j.position > 30 ? ' · resumes' : ''), function () { playRecording(j); }));
    });
    if (!done.length) list.appendChild(group(d.enabled ? 'Nothing recorded yet.' : 'Recording is off on this SignalHop.'));
    at = 0;
    mark();
  }).catch(function (e) { osd(e.message); });
}

// --- moving with the remote ---
function targets() { return zone === 'bar' ? [].slice.call(document.querySelectorAll('.tvbtn')) : [].slice.call(document.querySelectorAll('#list .ch')); }
function mark() {
  [].forEach.call(document.querySelectorAll('.focus'), function (e) { e.classList.remove('focus'); });
  var t = targets();
  if (!t.length) return;
  at = Math.max(0, Math.min(at, t.length - 1));
  t[at].classList.add('focus');
  if (zone === 'list') t[at].scrollIntoView(false);
}
function move(key) {
  if (zone === 'bar') {
    if (key === 'left') at--;
    if (key === 'right') at++;
    if (key === 'down') { zone = 'list'; at = Math.max(0, targets().map(function (b) { return b.classList.contains('on'); }).indexOf(true)); }
  } else {
    if (key === 'up' && at === 0) { zone = 'bar'; at = 0; } else if (key === 'up') at--;
    if (key === 'down') at++;
  }
  mark();
}

// --- playing ---
function attach(url) {
  if (hls) { hls.destroy(); hls = null; }
  if (video.canPlayType('application/vnd.apple.mpegurl')) { // the TV's own player, when it has HLS
    video.src = url;
    video.play();
    return;
  }
  loadHls(function () {
    if (!window.Hls || !Hls.isSupported()) { osd('This TV cannot play live streams.', true); return; }
    hls = new Hls({ liveSyncDurationCount: 2 });
    hls.loadSource(url);
    hls.attachMedia(video);
    video.play();
  });
}
function loadHls(done) {
  if (window.Hls) { done(); return; }
  var s = document.createElement('script');
  s.src = '/vendor/hls.min.js';
  s.onload = done;
  s.onerror = function () { osd('Could not load the video player.', true); };
  document.head.appendChild(s);
}
function start(body, label) {
  osd('Tuning ' + label + '…', true);
  body.session = session;
  body.quality = 'high';
  body.audio = 0;
  return api('/api/play', body).then(function (res) {
    session = res.session;
    attach(res.playlist);
    osd(label);
  }).catch(function (e) { osd(e.message, true); });
}
function play(num) {
  var c = channels.filter(function (x) { return x.GuideNumber === num; })[0];
  if (!c) { osd('No channel ' + num); return; }
  current = num;
  localStorage.setItem('signalhop.last', num);
  if (view === 'channels') renderChannels();
  start({ channel: num }, num + ' ' + c.GuideName + (nowLine(num) ? ' · ' + nowLine(num) : ''));
}
function playRecording(j) {
  current = null;
  start({ recording: j.id, offset: j.position > 30 ? j.position - 5 : 0 }, '▶ ' + j.title);
}
function step(dir) { // CH+ goes up in channel number, CH− down
  var list = shown().map(function (c) { return c.GuideNumber; }).sort(function (a, b) { return parseFloat(a) - parseFloat(b) || a.localeCompare(b); });
  if (!list.length) return;
  var i = list.indexOf(current);
  play(list[(i < 0 ? 0 : i + dir + list.length) % list.length]);
}
function togglePause() {
  if (!video.src && !hls) return;
  if (video.paused) { video.play(); osd('▶'); } else { video.pause(); osd('❚❚ Paused', true); }
}

// --- keys: webOS remote codes plus a keyboard's ---
var KEY = { 37: 'left', 38: 'up', 39: 'right', 40: 'down', 13: 'ok', 33: 'chup', 427: 'chup', 34: 'chdown', 428: 'chdown',
  415: 'play', 19: 'pause', 179: 'toggle', 10252: 'toggle', 32: 'toggle', 461: 'back', 8: 'back', 27: 'back' };
document.addEventListener('keydown', function (e) {
  var code = e.keyCode, k = KEY[code];
  var d = code >= 48 && code <= 57 ? code - 48 : code >= 96 && code <= 105 ? code - 96 : -1;
  if (d >= 0 || ((code === 190 || code === 110 || code === 189) && digits)) {
    digits += d >= 0 ? String(d) : '.';
    osd('Channel ' + digits, true);
    clearTimeout(digitTimer);
    digitTimer = setTimeout(function () { var n = digits; digits = ''; play(n); }, 1500);
    e.preventDefault();
    return;
  }
  if (!k) return;
  e.preventDefault();
  if (k === 'ok' && digits) { clearTimeout(digitTimer); var n = digits; digits = ''; play(n); return; }
  if (!$('help').hidden) { if (k === 'back' || k === 'ok') $('help').hidden = true; return; }
  if (document.body.classList.contains('full')) {
    if (k === 'back' || k === 'ok' || k === 'up' || k === 'down') document.body.classList.remove('full');
    else if (k === 'chup') step(1); else if (k === 'chdown') step(-1);
    else if (k === 'play' || k === 'pause' || k === 'toggle') togglePause();
    return;
  }
  if (k === 'up' || k === 'down' || k === 'left' || k === 'right') move(k);
  else if (k === 'ok') { var t = targets()[at]; if (t) t.click(); }
  else if (k === 'chup') step(1);
  else if (k === 'chdown') step(-1);
  else if (k === 'play') { if (video.paused) togglePause(); }
  else if (k === 'pause') { if (!video.paused) togglePause(); }
  else if (k === 'toggle') togglePause();
  else if (k === 'back') {
    if (view === 'recordings') { view = 'channels'; renderChannels(); } else document.body.classList.add('full');
  }
});

$('b-recordings').addEventListener('click', function () { view = 'recordings'; zone = 'list'; renderRecordings(); });
$('b-help').addEventListener('click', function () { $('help').hidden = false; });
$('b-exit').addEventListener('click', function () { localStorage.setItem('signalhop.tv', '0'); location.href = '/'; });
video.addEventListener('click', function () { document.body.classList.toggle('full'); });
video.addEventListener('error', function () { osd('The picture stopped. Press OK on a channel to try again.', true); });
window.addEventListener('pagehide', function () { if (session) navigator.sendBeacon('/api/stop', JSON.stringify({ session: session })); });

// Keep-alive and tuner labels; a paused viewer keeps its place, as on the full page.
setInterval(function () {
  if (session) api('/api/status?me=' + session + (video.paused ? '&paused=' + session : '')).catch(function () {});
}, 30000);
setInterval(function () { api('/api/guide').then(function (g) { guide = g || {}; if (view === 'channels') renderChannels(); }).catch(function () {}); }, 5 * 60000);

localStorage.setItem('signalhop.tv', '1'); // this device opens TV mode from now on
api('/api/channels').then(function (res) {
  channels = res.channels || [];
  renderChannels();
  var last = localStorage.getItem('signalhop.last');
  if (last && channels.some(function (c) { return c.GuideNumber === last; })) play(last);
  return api('/api/guide');
}).then(function (g) { guide = g || {}; renderChannels(); }).catch(function (e) { osd('Could not load channels: ' + e.message, true); });
