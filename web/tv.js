'use strict';
// TV remote mode: watching. Written for old TV browsers (webOS 4 has Chrome 53): no async/await,
// no arrow functions, no object spread, no optional chaining, no Element.append.
// tv-play.js plays, tv-list.js has the channel list, tv-guide.js the guide grid, tv-keys.js the remote.
var $ = function (id) { return document.getElementById(id); };
var video = $('video');
var logos = {}, channels = [], guide = {}, dvr = { jobs: [] }, session = null, current = null, hls = null;
var toastTimer = null, bannerTimer = null, scoreModeTV = '';
var bootVersion = null, updated = false; // after an update, the next channel change reloads the app
var pin = '', pinFor = null; // PIN lock (lock.go): typed with the number buttons, kept until the app closes; pinFor tries again

function away() {
  var e = new Error('SignalHop is not answering');
  e.offline = true;
  throw e;
}
function api(path, body) {
  var opts = body ? { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body), credentials: 'same-origin' } : { credentials: 'same-origin' };
  return fetch(path, opts).catch(away).then(function (r) {
    if (r.status === 401) { location.href = '/login?next=/tv'; throw new Error('Signed out'); }
    return r.json().catch(function () { return {}; }).then(function (j) {
      if (r.status >= 500 && !j.error) away(); // a proxy in front of it says so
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
  var r = current ? null : live.rec; // a recording: its name and how far in
  if (!show || !(current || r)) { $('banner').hidden = true; return; }
  var c = channel(current), g = guide[current] || [], p = g[0], now = Date.now() / 1000;
  $('b-num').textContent = r ? '▶' : current;
  $('b-title').textContent = r ? r.title + (r.episodeTitle ? ': ' + r.episodeTitle : '') : (c ? c.GuideName : '') + (p ? ' · ' + p.title : '');
  $('b-sub').textContent = r ? place(recTime()) + ' of ' + place(recEnd()) : p ? clock(p.start) + ' – ' + clock(p.end) + (g[1] ? ' · then: ' + g[1].title : '') + ' · REC to record' : 'No guide for this channel';
  var part = r ? recTime() / recEnd() : p ? (now - p.start) / (p.end - p.start) : 0;
  $('b-bar').style.width = Math.max(0, Math.min(100, part * 100)) + '%';
  $('b-clock').textContent = clock(now);
  $('banner').hidden = false;
  bannerTimer = setTimeout(function () { $('banner').hidden = true; }, 6000);
}

// tell shows a message that stays until OK or Back, for what must not be missed.
function tell(title) { choose(title, [{ label: 'OK', fn: function () {} }]); }
var RECORDING_OFF = 'Recording is off on this SignalHop: it has no recordings folder it can write to. Add one in its app settings on the NAS (Help explains).';
// planOf is the planned or running recording of a show; for start 0, what is being recorded now.
function planOf(num, start) {
  var now = Date.now() / 1000;
  return (dvr.jobs || []).filter(function (j) {
    return j.channel === num && (start ? j.start === start && (j.status === 'scheduled' || j.status === 'recording') : j.status === 'recording' && j.end > now);
  })[0];
}
// record is the REC button: it records a show (start 0: the one on now), or offers to cancel
// or stop a recording already set. What was watched of the show on now can be kept too.
function record(num, startAt, label) {
  api('/api/dvr').then(function (d) { // fresh, as a phone may have changed it
    dvr = d;
    if (!d.enabled) { tell(RECORDING_OFF); return; }
    var j = planOf(num, startAt), have = !startAt && live.playlist && !live.rec ? Math.floor(kept()) : 0;
    if (j) { unplan(j); return; }
    if (have < 60) { recordNow(num, startAt, label, 0); return; }
    var some = Math.min(have, 300);
    choose('● Record ' + label, [
      { label: 'From now', fn: function () { recordNow(num, 0, label, 0); } },
      { label: 'Include the show so far', fn: function () { recordNow(num, 0, label, -1); } },
      { label: 'Include the last ' + place(some), fn: function () { recordNow(num, 0, label, some); } },
      { label: 'Close', fn: function () {} }]);
  }).catch(function (e) { tell('Not recorded: ' + e.message); });
}
function recordNow(num, startAt, label, earlier) {
  api('/api/dvr/record', { channel: num, start: startAt, session: session || '', earlier: earlier }).then(function (d) {
    dvr = d;
    refreshGrid();
    var when = startAt ? new Date(startAt * 1000).toLocaleString([], { weekday: 'short', hour: 'numeric', minute: '2-digit' }) : 'now';
    tell('● Recording set: ' + label + ', ' + when + ' on ' + num + '. ' + (earlier ? 'The earlier part is saved as its own clip.' : 'A red dot marks it in the guide.'));
  }).catch(function (e) { tell('Not recorded: ' + e.message); });
}
function unplan(j) {
  var on = j.status === 'recording';
  choose((on ? '● Recording now: ' : '● Will be recorded: ') + j.title, [{ label: 'Keep recording it', fn: function () {} },
    { label: on ? 'Stop recording (what was recorded is kept)' : 'Do not record it', fn: function () {
      api('/api/dvr/jobs/' + j.id + '/cancel', {}).then(function (d) { dvr = d; refreshGrid(); toast(on ? 'Recording stopped.' : 'It will not be recorded.'); })
        .catch(function (e) { tell(e.message); });
    } }]);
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

// park leaves a stream but keeps it ready briefly, so coming back is instant.
function park(id) { if (id) navigator.sendBeacon('/api/stop', JSON.stringify({ session: id, park: true })); }
window.addEventListener('pagehide', function () { park(session); });
// showScore follows the game on now; behind live TV the score would give it away.
function showScore() {
  var on = !live.rec && current && live.delay + pausedFor() < 30 && (guide[current] || [])[0];
  scoreWatch(on ? current : '', on && on.title, scoreModeTV);
}
// Keep-alive and tuner labels; a paused viewer keeps its place, as on the full page.
function poll() {
  if (session) api('/api/status?me=' + session + (video.paused ? '&paused=' + session : '')).then(function (st) {
    if (st.version && bootVersion === null) bootVersion = st.version;
    else if (st.version && st.version !== bootVersion) updated = true;
    var t = (st.tuners || []).filter(function (x) { return x.channel === current && x.shared; })[0];
    $('b-viewers').textContent = t && !live.rec ? '👁 ' + t.shared + ' watching · ' : '';
    showScore();
  }).catch(function () {});
}
setInterval(poll, 30000);
var guideAt = 0; // when the guide was last asked for
function loadGuide() {
  guideAt = Date.now();
  return api('/api/guide').then(function (g) { guide = g || {}; refreshList(); });
}
setInterval(function () { if (guideDue(guide, guideAt)) loadGuide().catch(function () {}); }, 15000);

function boot() {
  localStorage.setItem('signalhop.tv', '1'); // this device opens TV mode from now on
  var last = localStorage.getItem('signalhop.last');
  if (last) play(last); // tune before the channel list arrives: the slow part runs on the server
  loadChannels();
  api('/api/dvr').then(function (d) { dvr = d; }).catch(function () {});
}
function loadChannels() {
  api('/api/channels').then(function (res) {
    channels = res.channels || [];
    if ((!again || (current && !channel(current))) && shown().length) play(shown()[0].GuideNumber); // first visit, or the last channel is gone
    refreshList();
    return loadGuide();
  }).then(function () {
    banner(!$('banner').hidden);
    api('/api/guide/logos').then(function (l) { logos = l || {}; }).catch(function () {});
    api('/api/display').then(function (d) {
      var c = document.documentElement.classList;
      if (d.tvText === 'large') c.add('text-large');
      if (d.ccSize) c.add('cc-' + d.ccSize);
      if (d.ccBack === 'clear') c.add('cc-clear');
      scoreModeTV = d.score || '';
    }).catch(function () {});
  })
    .catch(function (e) { // the TV can be on before the NAS or the tuner is
      if (!channels.length) toast('Could not load channels: ' + e.message + '. Trying again…', true);
      setTimeout(loadChannels, 15000);
    });
}
