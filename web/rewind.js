'use strict';
// Pause and rewind for live TV, and the seek bar for recordings. The server keeps
// the last hours of chunks; the player asks for the live playlist moved `delay`
// seconds into the past (see timeshift.go). A recording plays the same way from
// an offset; seeking outside what has been converted restarts it there.
const tv = { playlist: '', delay: 0, keep: 0, since: 0, rec: null, offset: 0, pausedAt: 0 };

function fmtTime(s) {
  s = Math.max(0, Math.round(s));
  const h = Math.floor(s / 3600), m = Math.floor(s / 60) % 60, sec = String(s % 60).padStart(2, '0');
  return h ? `${h}:${String(m).padStart(2, '0')}:${sec}` : `${m}:${sec}`;
}

// startRewind is called after each successful play with the server's answer.
function startRewind(res, rec = null, offset = 0) {
  closeClip(); // a new channel or recording ends a cut in progress (clip.js)
  Object.assign(tv, { playlist: res.playlist, delay: 0, keep: res.rewind || 0, since: Date.now(), rec, offset, pausedAt: 0 });
  $('#rewind').hidden = !tv.keep;
  video.controls = !tv.keep; // the browser's own controls would show through behind the rewind bar
  $('#rw-live').hidden = !!rec;
  renderRewind();
}

function stopRewind() { closeClip(); tv.playlist = ''; tv.rec = null; $('#rewind').hidden = true; $('#skip-ad').hidden = true; video.controls = true; }

function age() { return (Date.now() - tv.since) / 1000; }
function lag() { return hls && hls.latency ? hls.latency : 3; }
// edge is the media position of the newest chunk: seconds of the recording, or seconds since tuning.
function edge() {
  const e = tv.offset + age();
  return tv.rec && tv.rec.length ? Math.min(e, tv.rec.length) : e;
}
function position() { return Math.max(tv.offset, edge() - tv.delay - lag()); }
function available() { return Math.min(age(), tv.keep); }

function reattach() {
  teardownPlayer();
  attach(tv.playlist + '?delay=' + Math.round(tv.delay));
}

// seekTo moves to a media position; inside the kept chunks it is quick, otherwise a recording restarts there.
function seekTo(target) {
  const d = edge() - target - lag();
  if (tv.rec && (d < 0 || target < edge() - available())) {
    playRecording(tv.rec, Math.max(0, target));
    return;
  }
  tv.delay = Math.max(0, Math.min(available(), d));
  reattach();
}

function renderRewind() {
  if (!tv.playlist) return;
  const pos = position();
  const total = tv.rec ? (tv.rec.length || edge()) : available();
  const start = tv.rec ? 0 : edge() - available();
  const frac = total > 0 ? (pos - start) / total : 1;
  $('#rw-pos').style.left = `calc(${Math.min(100, Math.max(0, frac * 100))}% - 2px)`;
  $('#rw-buf').style.left = tv.rec ? `${(Math.max(0, edge() - available()) / Math.max(1, total)) * 100}%` : '0';
  $('#rw-buf').style.width = tv.rec ? `${(available() / Math.max(1, total)) * 100}%` : '100%';
  $('#rw-track').setAttribute('aria-valuenow', Math.round(frac * 100));
  const behind = edge() - lag() - pos;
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
  const total = tv.rec ? (tv.rec.length || edge()) : available();
  seekTo((tv.rec ? 0 : edge() - available()) + frac * total);
});
$('#rw-track').addEventListener('keydown', (e) => {
  if (e.key === 'ArrowLeft') { e.preventDefault(); seekTo(position() - 10); }
  if (e.key === 'ArrowRight') { e.preventDefault(); seekTo(position() + 30); }
});

// After a pause the player has fallen behind by the paused time: keep that place.
video.addEventListener('pause', () => { if (tv.playlist) tv.pausedAt = Date.now(); renderRewind(); });
video.addEventListener('play', () => {
  if (!tv.playlist || !tv.pausedAt) return;
  const paused = (Date.now() - tv.pausedAt) / 1000;
  tv.pausedAt = 0;
  if (paused > 2) {
    tv.delay = Math.min(available(), tv.delay + paused);
    reattach();
  }
});
setInterval(renderRewind, 1000);

// Recordings remember where playback stopped.
setInterval(() => {
  if (tv.rec && !video.paused) {
    postJSON(`/api/dvr/jobs/${tv.rec.id}/position`, { position: Math.round(position()), profile: profileName }).catch(() => {});
  }
}, 15000);
video.addEventListener('ended', () => { if (tv.rec) showOverlay({ hint: `End of ${tv.rec.title}.` }); });
