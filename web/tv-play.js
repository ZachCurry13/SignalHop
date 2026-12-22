'use strict';
// TV remote mode: playing a channel or a recording, moving around in it, and trying again when
// its stream drops. Old-browser JavaScript (webOS 4 has Chrome 53); tv.js has what is around it.
var live = { playlist: '', keep: 0, delay: 0, pausedAt: 0, rec: null, offset: 0, since: 0, at: 0 };
var viewer = Math.random().toString(36).slice(2); // lets a newer pick end one that is still opening (stream_ctl.go)
var starts = 0;       // counts starts, to ignore answers to buttons pressed since
var again = null;     // starts what was last picked again
var starting = false; // a start, or the wait before the next try, is under way
var tries = 0;        // since the stream dropped; 0 once the picture plays or something is picked
var clockWas = null;  // the picture's own clock when live.at was last right

function attach(url) {
  live.pausedAt = 0;
  if (hls) { hls.destroy(); hls = null; }
  // The TV's own player on LG and where there is no other; some desktop browsers claim HLS and then fail.
  if (video.canPlayType('application/vnd.apple.mpegurl') && (/Web0S|webOS/.test(navigator.userAgent) || !window.MediaSource)) {
    video.src = url;
    video.play();
    return;
  }
  loadHls(function () {
    if (!window.Hls || !Hls.isSupported()) { toast('This TV cannot play live streams.', true); return; }
    if (hls) hls.destroy();
    hls = new Hls({ liveSyncDurationCount: 6 }); // begins with the first of the 6 chunks offered, as on the full page
    hls.on(Hls.Events.ERROR, function (ev, d) { if (d.fatal) retry('The stream dropped'); });
    hls.on(Hls.Events.FRAG_CHANGED, function (ev, d) { // a chunk's number is its second of the stream
      if (live.rec) { live.at = live.offset + d.frag.sn + video.currentTime - d.frag.start; clockWas = video.currentTime; }
    });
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

function start(body, label, rec) { // rec: the recording played, or null for live TV
  var n = ++starts;
  starting = true;
  live.pausedAt = 0;
  again = function () { if (rec && live.rec === rec) body.offset = recTime(); start(body, label, rec); };
  toast('Tuning ' + label + '…', true);
  body.viewer = viewer;
  body.session = session; // to be put away, and sent once: a second quick press would put away what the first got back
  session = null;
  body.quality = 'high';
  body.audio = 0;
  body.pin = pin;
  api('/api/play', body).then(function (res) {
    if (n !== starts) { park(res.session); return; } // something else was picked meanwhile
    starting = false;
    session = res.session;
    var from = body.offset || 0;
    live = { playlist: res.playlist, keep: res.rewind || 0, delay: 0, pausedAt: 0, rec: rec, offset: from, since: Date.now() - (res.age || 0) * 1000, at: from };
    loadCues(rec);
    if (rec) attach(res.playlist); else relive(0);
    toast('');
  }).catch(function (e) {
    if (n !== starts) return;
    starting = false;
    if (/locked|wrong PIN/i.test(e.message)) { pinFor = function () { start(body, label, rec); }; pin = ''; toast(e.message + ' · type the PIN, then OK', true); return; }
    if (e.offline || (tries && !/^all tuners are busy/i.test(e.message))) { retry(e.message, e.offline); return; }
    toast(e.message, true);
  });
}
function play(num) {
  var c = channel(num);
  if (channels.length && !c) { toast('No channel ' + num); return; }
  if (updated) { localStorage.setItem('signalhop.last', num); location.reload(); return; } // opens on this channel, new version
  current = num;
  tries = 0;
  localStorage.setItem('signalhop.last', num);
  refreshList();
  banner(true);
  start({ channel: num }, num + (c ? ' ' + c.GuideName : ''), null);
}
function playRecording(j, at) { // without a place, where it was left
  current = null;
  tries = 0;
  banner(false);
  start({ recording: j.id, offset: at === undefined ? (j.position > 30 ? j.position - 5 : 0) : at }, '▶ ' + j.title, j);
}
function step(dir) { // CH+ goes up in channel number, CH− down
  var list = shown().map(function (c) { return c.GuideNumber; }).sort(function (a, b) { return parseFloat(a) - parseFloat(b) || a.localeCompare(b); });
  if (!list.length) return;
  var i = list.indexOf(current);
  play(list[(i < 0 ? 0 : i + dir + list.length) % list.length]);
}

// retry starts the channel or recording again after its stream dropped, with longer and longer
// waits: 6 tries in about 45 seconds. While SignalHop itself does not answer (an update, a NAS
// starting up after the TV) it goes on until it does.
function retry(why, offline) {
  if (!again || starting || live.pausedAt) return; // paused: pressing play finds out and comes back here
  starting = true;
  why = why.replace(/\.?$/, '. ');
  if (tries >= 6 && !offline) { toast(why + 'Six tries did not bring it back. Pick a channel to try again.', true); return; }
  tries++;
  toast(why + 'Trying again…', true);
  var n = starts;
  setTimeout(function () { if (n === starts) again(); }, Math.min(tries * 2, 15) * 1000);
}
video.addEventListener('error', function () { if (!hls && video.getAttribute('src')) retry('The stream dropped'); });
video.addEventListener('ended', function () { if (!live.rec) retry('The stream stopped'); }); // live TV has no end
// The TV's own player can freeze without an error: 20 seconds without movement counts as a drop.
// A first stall at the very edge of live TV gives the picture its margin (relive).
var still = 0, stillAt = -1, stillWhen = 0;
setInterval(function () {
  var went = video.currentTime - stillAt, lost = (Date.now() - stillWhen) / 1000 - went;
  stillAt = video.currentTime;
  stillWhen = Date.now();
  if (video.paused || document.hidden || !live.playlist) { still = 0; return; }
  still = went ? 0 : still + 1;
  if (still >= 4) { still = 0; retry('The picture stopped'); return; }
  if (went >= 0 && lost > 1 && !live.rec && live.delay < LIVE_MARGIN && !starting && kept() > 15) relive(live.delay);
}, 5000);

// --- moving around ---
// recTime is the place in a recording by the picture's own clock, so a pause, a stall or a
// dropped stream does not move it.
function recTime() {
  if (clockWas !== null && video.currentTime > clockWas) { live.at += video.currentTime - clockWas; clockWas = video.currentTime; }
  return live.at;
}
video.addEventListener('emptied', function () { clockWas = null; });
video.addEventListener('playing', function () { tries = 0; if (clockWas === null) clockWas = video.currentTime; });

function pausedFor() { return live.pausedAt ? (Date.now() - live.pausedAt) / 1000 : 0; }
function recEnd() { // how long the recording is; one still running grows until its show ends
  var r = live.rec;
  return r.length || Math.max(1, Math.min(Date.now() / 1000, r.end + 60 * (dvr.settings && dvr.settings.padAfter || 0)) - r.began);
}
function kept() { return Math.min((Date.now() - live.since) / 1000, live.keep); } // seconds of live TV to go back to
function place(s) { // as fmtTime on the page: 1:05, or 1:02:05
  s = Math.max(0, Math.round(s));
  var h = Math.floor(s / 3600), m = Math.floor(s / 60) % 60;
  return (h ? h + ':' + ('0' + m).slice(-2) : m) + ':' + ('0' + s % 60).slice(-2);
}

// Live TV rewinds by asking for the playlist moved back `delay` seconds, as the full page does.
// "Live" on the TV sits LIVE_MARGIN seconds behind the newest chunk: the TV's own player
// keeps only ~3 s of 1 s chunks, so at the very edge any hiccup stalls the picture. A channel
// just tuned has no 6 seconds yet, and waiting for them froze every one after its first
// second: it starts at the edge and moves back when it first stalls (the timer above).
var LIVE_MARGIN = 6;
function relive(delay) {
  live.delay = Math.max(kept() > LIVE_MARGIN ? LIVE_MARGIN : 0, Math.min(kept() - 4, delay)); // 4: some of it must be there to start with
  attach(live.playlist + '?delay=' + Math.round(live.delay));
  showScore();
}
function inRec(to) { return Math.max(0, Math.min(to, recEnd() - 5)); }
// seekRec moves a recording to a place: one this stream has already prepared, by the playlist
// moved back as for live TV; any other, by starting the recording there.
function seekRec(to) {
  var age = (Date.now() - live.since) / 1000;
  to = inRec(to);
  // hls.js begins with the first of the 6 chunks offered, the TV's own player about 4 seconds before the last one's end
  var back = Math.round(age) - Math.floor(to - live.offset) - (hls ? 6 : 4);
  if (back < 0 || to < live.offset + Math.max(0, age - live.keep + 10)) { playRecording(live.rec, to); return; }
  live.at = to;
  attach(live.playlist + '?delay=' + back);
}
function togglePause(want) {
  if (!live.playlist || (want === 'play' && !video.paused) || (want === 'pause' && video.paused)) return;
  if (!video.paused) {
    video.pause();
    live.pausedAt = Date.now();
    toast('❚❚ Paused', true);
    poll(); // at once: the server drops a stream that nobody fetches for 15 seconds
    return;
  }
  var gone = pausedFor();
  live.pausedAt = 0;
  toast('▶');
  if (!live.rec) { if (gone) relive(live.delay + gone); else video.play(); return; }
  if (live.rec.length && recTime() > live.rec.length - 5) playRecording(live.rec, 0); // it had ended
  else if (gone > 2) seekRec(recTime());
  else video.play();
}
var jump = 0, jumpTimer = null; // in a recording, several presses in a row make one jump
function skip(sec) {
  if (!live.playlist) return;
  if (live.rec) {
    var n = starts;
    jump += sec;
    toast((jump < 0 ? '◀◀ ' : '▶▶ ') + place(inRec(recTime() + jump)), true);
    clearTimeout(jumpTimer);
    jumpTimer = setTimeout(function () {
      var to = recTime() + jump;
      jump = 0;
      toast('');
      if (n === starts) seekRec(to);
    }, 600);
    return;
  }
  if (!live.keep) { toast('Rewind needs a recordings folder on SignalHop.'); return; }
  if (sec > 0 && live.delay <= LIVE_MARGIN && !live.pausedAt) { toast('Live'); return; }
  relive(live.delay + pausedFor() - sec);
  toast(live.delay > LIVE_MARGIN ? Math.round(live.delay) + ' s behind live' : 'Live');
}
function toLive() { if (live.playlist && !live.rec) { relive(0); toast('Live'); } }
