'use strict';
// TV remote mode: watching. Written for old TV browsers (webOS 4 has Chrome 53): no async/await,
// no arrow functions, no object spread, no optional chaining, no Element.append.
// tv-list.js has the channel list, tv-guide.js the guide grid, tv-keys.js the remote.
var $ = function (id) { return document.getElementById(id); };
var video = $('video');
var logos = {}, channels = [], guide = {}, dvr = { jobs: [] }, session = null, current = null, hls = null;
var live = { playlist: '', keep: 0, delay: 0, pausedAt: 0, rec: false, offset: 0, since: 0, shift: 0 };
var toastTimer = null, bannerTimer = null, scoreModeTV = '';
var bootVersion = null, updated = false; // after an update, the next channel change reloads the app
var pin = '', pinFor = null; // PIN lock (lock.go): typed with the number buttons, kept until the app closes; pinFor tries again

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
function channel(num) { return channels.filter(function (c) { return c.GuideNumber === num; })[0]; }
function nowLine(num) {
  var g = guide[num] || [];
  return g[0] ? g[0].title + ' · until ' + clock(g[0].end) + (g[1] ? ' · then ' + g[1].title : '') : '';
}
function toast(text, stay) {
  $('toast').textContent = text;
  clearTimeout(toastTimer);
  if (!stay) toastTimer = setTimeout(function () { $('toast').textContent = ''; }, 4000);
}

// The banner: channel, the show on now and what's next; shown after a change and on INFO.
function banner(show) {
  clearTimeout(bannerTimer);
  if (!show || !current) { $('banner').hidden = true; return; }
  var c = channel(current), g = guide[current] || [], p = g[0], now = Date.now() / 1000;
  $('b-num').textContent = current;
  $('b-title').textContent = (c ? c.GuideName : '') + (p ? ' · ' + p.title : '');
  $('b-sub').textContent = p ? clock(p.start) + ' – ' + clock(p.end) + (g[1] ? ' · then: ' + g[1].title : '') + ' · REC to record' : 'No guide for this channel';
  $('b-bar').style.width = p ? Math.max(0, Math.min(100, (now - p.start) / (p.end - p.start) * 100)) + '%' : '0';
  $('b-clock').textContent = clock(now);
  $('banner').hidden = false;
  bannerTimer = setTimeout(function () { $('banner').hidden = true; }, 6000);
}

// --- playing ---
function attach(url) {
  if (hls) { hls.destroy(); hls = null; }
  // The TV's own player on LG and where there is no other; some desktop browsers claim HLS and then fail.
  if (video.canPlayType('application/vnd.apple.mpegurl') && (/Web0S|webOS/.test(navigator.userAgent) || !window.MediaSource)) {
    video.src = url;
    video.play();
    return;
  }
  loadHls(function () {
    if (!window.Hls || !Hls.isSupported()) { toast('This TV cannot play live streams.', true); return; }
    hls = new Hls({ liveSyncDurationCount: 3 });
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
  s.onerror = function () { toast('Could not load the video player.', true); };
  document.head.appendChild(s);
}
function start(body, label, rec) { // rec: the recording played, or false for live TV
  toast('Tuning ' + label + '…', true);
  body.session = session;
  body.quality = 'high';
  body.audio = 0;
  body.pin = pin;
  return api('/api/play', body).then(function (res) {
    session = res.session;
    live = { playlist: res.playlist, keep: res.rewind || 0, delay: 0, pausedAt: 0, rec: rec, offset: body.offset || 0, since: Date.now(), shift: 0 };
    loadCues(rec);
    if (rec) attach(res.playlist); else relive(0);
    toast('');
  }).catch(function (e) {
    if (/locked|wrong PIN/i.test(e.message)) { pinFor = function () { start(body, label, rec); }; pin = ''; toast(e.message + ' · type the PIN, then OK', true); return; }
    toast(e.message, true);
  });
}
function play(num) {
  var c = channel(num);
  if (channels.length && !c) { toast('No channel ' + num); return; }
  if (updated) { localStorage.setItem('signalhop.last', num); location.reload(); return; } // opens on this channel, new version
  current = num;
  localStorage.setItem('signalhop.last', num);
  refreshList();
  banner(true);
  start({ channel: num }, num + (c ? ' ' + c.GuideName : ''), null);
}
function playRecording(j) {
  current = null;
  banner(false);
  start({ recording: j.id, offset: j.position > 30 ? j.position - 5 : 0 }, '▶ ' + j.title, j);
}
function step(dir) { // CH+ goes up in channel number, CH− down
  var list = shown().map(function (c) { return c.GuideNumber; }).sort(function (a, b) { return parseFloat(a) - parseFloat(b) || a.localeCompare(b); });
  if (!list.length) return;
  var i = list.indexOf(current);
  play(list[(i < 0 ? 0 : i + dir + list.length) % list.length]);
}

// Live TV rewinds by asking for the playlist moved back `delay` seconds, as the full page does.
// "Live" on the TV sits LIVE_MARGIN seconds behind the newest chunk: the TV's own player
// keeps only ~3 s of 1 s chunks, so at the very edge any hiccup stalls the picture.
var LIVE_MARGIN = 6;
function relive(delay) {
  live.delay = Math.max(0, Math.min(live.keep, delay));
  var margin = live.keep >= LIVE_MARGIN ? LIVE_MARGIN : 0;
  attach(live.playlist + '?delay=' + Math.round(live.delay + margin));
}
function togglePause(want) {
  if (!live.playlist || (want === 'play' && !video.paused) || (want === 'pause' && video.paused)) return;
  if (!video.paused) { video.pause(); live.pausedAt = Date.now(); toast('❚❚ Paused', true); return; }
  toast('▶');
  live.shift -= (Date.now() - live.pausedAt) / 1000; // the recording did not move while paused
  if (!live.rec && live.pausedAt) relive(live.delay + (Date.now() - live.pausedAt) / 1000); else video.play();
  live.pausedAt = 0;
}
function skip(sec) {
  if (!live.playlist) return;
  if (live.rec) { video.currentTime = Math.max(0, video.currentTime + sec); live.shift += sec; return; }
  if (!live.keep) { toast('Rewind needs a recordings folder on SignalHop.'); return; }
  relive(live.delay - sec);
  toast(live.delay ? Math.round(live.delay) + ' s behind live' : 'Live');
}
function toLive() { if (live.playlist && !live.rec) { relive(0); toast('Live'); } }

// tell shows a message that stays until OK or Back, for what must not be missed.
function tell(title) { choose(title, [{ label: 'OK', fn: function () {} }]); }
var RECORDING_OFF = 'Recording is off on this SignalHop: it has no recordings folder it can write to. Add one in its app settings on the NAS (Help explains).';
function record(num, startAt, label) {
  if (dvr.enabled === false) { tell(RECORDING_OFF); return; }
  api('/api/dvr/record', { channel: num, start: startAt }).then(function (d) {
    dvr = d;
    refreshGrid();
    var when = startAt ? new Date(startAt * 1000).toLocaleString([], { weekday: 'short', hour: 'numeric', minute: '2-digit' }) : 'now';
    tell('● Recording set: ' + label + ', ' + when + ' on ' + num + '. A red dot marks it in the guide.');
  }).catch(function (e) { tell('Not recorded: ' + e.message); });
}
// An LG app that differs from this SignalHop: say how to update it, once per version.
(function () {
  var m = /[?&]app=([0-9]+\.[0-9]+\.[0-9]+)/.exec(location.search);
  if (!m) return;
  api('/api/version').then(function (v) {
    if (!/^[0-9]+\.[0-9]+\.[0-9]+$/.test(v.version) || v.version === m[1] || localStorage.getItem('signalhop.appnote') === v.version) return;
    localStorage.setItem('signalhop.appnote', v.version);
    tell('The SignalHop TV app ' + v.version + ' is ready. TVs set up with the setup command update by themselves at the next TV start; otherwise run the setup command again (Help → TVs on the phone page).');
  }).catch(function () {});
})();
function captions() {
  if (live.rec && cues.length) { cuesOn = !cuesOn; toast('Captions ' + (cuesOn ? 'on' : 'off')); return; }
  var t = video.textTracks && video.textTracks[0];
  if (!t && liveCCOK()) { cuesOn = !cuesOn; localStorage.setItem('signalhop.cc', cuesOn ? '1' : '0'); $('cues').hidden = true; toast('AI captions ' + (cuesOn ? 'on: about 10 seconds behind' : 'off')); return; }
  if (!t) { toast('No captions on this channel. AI captions can make them: ⚙ Settings → AI on a phone or computer.'); return; }
  t.mode = t.mode === 'showing' ? 'hidden' : 'showing';
  toast('Captions ' + (t.mode === 'showing' ? 'on' : 'off'));
}

video.addEventListener('error', function () { toast('The picture stopped. Change channel to try again.', true); });
window.addEventListener('pagehide', function () { // keeps the channel ready briefly, so reopening is instant
  if (session) navigator.sendBeacon('/api/stop', JSON.stringify({ session: session, park: true }));
});
// Keep-alive and tuner labels; a paused viewer keeps its place, as on the full page.
setInterval(function () {
  if (session) api('/api/status?me=' + session + (video.paused ? '&paused=' + session : '')).then(function (st) {
    if (st.version && bootVersion === null) bootVersion = st.version;
    else if (st.version && st.version !== bootVersion) updated = true;
    var t = (st.tuners || []).filter(function (x) { return x.channel === current && x.shared; })[0];
    $('b-viewers').textContent = t && !live.rec ? '👁 ' + t.shared + ' watching · ' : '';
    var on = !live.rec && current && (guide[current] || [])[0];
    scoreWatch(on ? current : '', on && on.title, scoreModeTV);
  }).catch(function () {});
}, 30000);
setInterval(function () { api('/api/guide').then(function (g) { guide = g || {}; refreshList(); }).catch(function () {}); }, 5 * 60000);

function boot() {
  localStorage.setItem('signalhop.tv', '1'); // this device opens TV mode from now on
  var last = localStorage.getItem('signalhop.last');
  if (last) play(last); // tune before the channel list arrives: the slow part runs on the server
  api('/api/channels').then(function (res) {
    channels = res.channels || [];
    if ((!last || !channel(last)) && shown().length) play(shown()[0].GuideNumber); // first visit, or the last channel is gone
    refreshList();
    return api('/api/guide');
  }).then(function (g) {
    guide = g || {}; refreshList(); banner(!$('banner').hidden);
    api('/api/guide/logos').then(function (l) { logos = l || {}; }).catch(function () {});
    api('/api/display').then(function (d) {
      var c = document.documentElement.classList;
      if (d.tvText === 'large') c.add('text-large');
      if (d.ccSize) c.add('cc-' + d.ccSize);
      if (d.ccBack === 'clear') c.add('cc-clear');
      scoreModeTV = d.score || '';
    }).catch(function () {});
  })
    .catch(function (e) { toast('Could not load channels: ' + e.message, true); });
  api('/api/dvr').then(function (d) { dvr = d; }).catch(function () {});
}
