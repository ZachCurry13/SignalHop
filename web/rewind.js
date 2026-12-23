'use strict';
// Pause and rewind for live TV, and the seek bar for recordings. The server keeps
// the last hours of chunks; the player asks for the live playlist moved `delay`
// seconds into the past (see timeshift.go). A recording plays the same way from
// an offset; seeking outside what has been converted restarts it there.
const OFFERED = 6;   // chunks in each playlist, a second each; a player always begins with the first
const tv = { playlist: '', delay: 0, keep: 0, since: 0, rec: null, offset: 0, pausedAt: 0, pausedLag: 0, at: 0 };
let startLag = 4;    // seconds behind the newest chunk at "Live"; measured each time that starts
let started = false; // the picture has moved since the player was attached
let clockWas = null; // the picture's own clock when tv.at was last right

function fmtTime(s) {
  s = Math.max(0, Math.round(s));
  const h = Math.floor(s / 3600), m = Math.floor(s / 60) % 60, sec = String(s % 60).padStart(2, '0');
  return h ? `${h}:${String(m).padStart(2, '0')}:${sec}` : `${m}:${sec}`;
}

// startRewind is called after each successful play with the server's answer.
function startRewind(res, rec = null, offset = 0) {
  closeClip(); // a new channel or recording ends a cut in progress (clip.js)
  // age: a channel that was kept ready already has some of the past to go back to
  Object.assign(tv, { playlist: res.playlist, delay: 0, keep: res.rewind || 0, since: Date.now() - (res.age || 0) * 1000, rec, offset, pausedAt: 0, at: offset });
  $('#rewind').hidden = !tv.keep;
  $('#rw-clip').hidden = !!rec && rec.status === 'recording'; // clips are cut from finished files
  video.controls = !tv.keep; // the browser's own controls would show through behind the rewind bar
  $('#rw-live').hidden = !!rec;
  renderRewind();
}

function stopRewind() { closeClip(); tv.playlist = ''; tv.rec = null; $('#rewind').hidden = true; $('#skip-ad').hidden = true; video.controls = true; }

function age() { return (Date.now() - tv.since) / 1000; }
// lag is how far the picture is behind the newest chunk it could play: more after a pause or a stall.
// While paused it goes by the clock, because a phone that is locked stops the player's own count.
function lag() {
  if (tv.pausedAt) return tv.pausedLag + (Date.now() - tv.pausedAt) / 1000;
  return hls && hls.latency ? hls.latency : tv.delay ? OFFERED : startLag;
}
// oldest and edge are the first and last second ready to play: places in the recording, or seconds since tuning.
function oldest() { return tv.offset + Math.max(0, age() - tv.keep + 10); } // 10: it is not deleted while it is fetched
function edge() {
  const e = tv.offset + age();
  return tv.rec ? Math.min(e, recEnd()) : e;
}
// recEnd is how long the recording is; one still running grows until its show ends.
function recEnd() {
  const r = tv.rec;
  return r.length || Math.max(1, Math.min(Date.now() / 1000, r.end + 60 * (dvr.settings.padAfter || 0)) - r.began);
}
function position() {
  if (tv.rec) { followClock(); return tv.at; }
  return Math.max(0, edge() - tv.delay - lag());
}
function behindLive() { return edge() - startLag - position(); }
function available() { return edge() - oldest(); }

// tv.at is the place in a recording. A chunk's number is its second of the stream, so hls.js,
// which tells the chunk on screen, gives it exactly; for Safari's own player it is worked out
// once, when the picture starts. In between it goes by the picture's own clock: it stands still
// while the stream stalls or is gone, so captions, clips, resuming and reconnecting stay right.
function onChunk(frag) {
  if (!tv.rec) return;
  tv.at = tv.offset + frag.sn + video.currentTime - frag.start;
  clockWas = video.currentTime;
}
video.addEventListener('emptied', () => { started = false; clockWas = null; });
video.addEventListener('playing', () => { started = true; });
function followClock() {
  if (!started || (hls && !hls.latency && video.currentTime < 2)) return; // hls.js knows its lag a moment later
  if (clockWas === null) {
    if (!tv.delay) startLag = lag();
    tv.at = Math.max(tv.offset, tv.offset + age() - tv.delay - lag());
  } else if (video.currentTime > clockWas) {
    tv.at += video.currentTime - clockWas;
  }
  clockWas = video.currentTime;
}

function reattach() {
  teardownPlayer();
  attach(tv.playlist + '?delay=' + tv.delay);
}

// seekTo moves to a media position; inside the kept chunks it is quick, otherwise a recording restarts there.
function seekTo(target) {
  target = tv.rec ? Math.min(target, recEnd() - 5) : Math.max(target, oldest());
  const back = Math.round(age()) - Math.floor(target - tv.offset) - OFFERED; // puts the target's chunk first
  if (tv.rec && (back < 0 || target < oldest())) {
    playRecording(tv.rec, Math.max(0, target));
    return;
  }
  tv.delay = Math.max(0, back);
  tv.at = target;
  reattach();
}

function renderRewind() {
  if (!tv.playlist) return;
  const pos = position();
  const total = tv.rec ? recEnd() : available();
  const start = tv.rec ? 0 : oldest();
  const frac = total > 0 ? (pos - start) / total : 1;
  $('#rw-pos').style.left = `calc(${Math.min(100, Math.max(0, frac * 100))}% - 2px)`;
  $('#rw-buf').style.left = tv.rec ? `${(oldest() / Math.max(1, total)) * 100}%` : '0';
  $('#rw-buf').style.width = tv.rec ? `${(available() / Math.max(1, total)) * 100}%` : '100%';
  $('#rw-track').setAttribute('aria-valuenow', Math.round(frac * 100));
  const behind = behindLive();
  $('#rw-time').textContent = tv.rec ? `${fmtTime(pos)} / ${fmtTime(total)}` : behind < 5 ? 'Live' : '−' + fmtTime(behind);
  $('#rw-pause').textContent = video.paused ? '▶' : '⏸';
  $('#rw-pause').setAttribute('aria-label', video.paused ? 'Play' : 'Pause');
  const r = tv.rec || {};
  const marks = [...(r.ads || []).map((a) => [a[0], a[1], 'Skip ad']),
    ...(r.intro ? [[...r.intro, 'Skip intro']] : []), ...(r.credits ? [[...r.credits, 'Skip credits']] : [])];
  const m = tv.rec && marks.find((a) => pos >= a[0] && pos < a[1] - 1);
  $('#skip-ad').hidden = !m;
  $('#skip-ad').dataset.to = m ? m[1] : '';
  if (m) $('#skip-ad').textContent = m[2] + ' ▸▸';
}

$('#rw-pause').addEventListener('click', () => (video.paused ? video.play() : video.pause()));
$('#rw-back').addEventListener('click', () => seekTo(position() - 10));
$('#rw-fwd').addEventListener('click', () => seekTo(position() + 30));
$('#rw-live').addEventListener('click', () => { tv.delay = 0; reattach(); });
$('#skip-ad').addEventListener('click', (e) => seekTo(Number(e.target.dataset.to)));
$('#rw-track').addEventListener('click', (e) => {
  const box = e.currentTarget.getBoundingClientRect();
  const frac = (e.clientX - box.left) / box.width;
  const total = tv.rec ? recEnd() : available();
  seekTo((tv.rec ? 0 : oldest()) + frac * total);
});
$('#rw-track').addEventListener('keydown', (e) => {
  if (e.key === 'ArrowLeft') { e.preventDefault(); seekTo(position() - 10); }
  if (e.key === 'ArrowRight') { e.preventDefault(); seekTo(position() + 30); }
});

// carriesOn: after a short pause nothing has to be done. The player went on loading meanwhile, up
// to 30 seconds ahead, so what comes next is at hand or still offered.
function carriesOn() {
  if (!hls) return Date.now() - tv.pausedAt < 2000;
  const b = video.buffered;
  return hls.loadingEnabled && b.length > 0 && lag() - (b.end(b.length - 1) - video.currentTime) < OFFERED - 2;
}
// After a longer one the player has fallen behind by the paused time: keep that place.
video.addEventListener('pause', () => {
  if (tv.playlist) { tv.pausedLag = lag(); tv.pausedAt = Date.now(); }
  renderRewind();
});
video.addEventListener('play', () => {
  if (!tv.playlist || !tv.pausedAt) return;
  const p = position();
  if (tv.rec && p > recEnd() - 1) playRecording(tv.rec); // it had ended: from the start
  else if (carriesOn()) tv.pausedAt = 0;
  else seekTo(p);
});
setInterval(() => { followClock(); renderRewind(); }, 1000);

// Recordings remember where playback stopped.
setInterval(() => {
  if (tv.rec && started && !video.paused) {
    postJSON(`/api/dvr/jobs/${tv.rec.id}/position`, { position: Math.round(position()), profile: profileName }).catch(() => {});
  }
}, 15000);
video.addEventListener('ended', () => {
  if (!tv.rec) return;
  tv.at = recEnd();
  showOverlay({ hint: `End of ${tv.rec.title}.` });
});
