'use strict';
// Clips: while watching live TV (what is still in the rewind buffer) or a saved
// recording, pick a start and an end on the picture and save that part as an MP4.
const clipBar = $('#clipbar');
let clipMark = null; // {a, b}: positions on the rewind bar's scale (see rewind.js position())
let clipSaving = false;

function clipLimit() { return tv.rec ? recEnd() : edge() - startLag; }
function clipLabel(x) { return tv.rec ? fmtTime(x) : '−' + fmtTime(edge() - x); }

function renderClip() {
  const m = clipMark;
  $('#clip-at').textContent = clipLabel(m.a);
  $('#clip-bt').textContent = clipLabel(m.b);
  const len = Math.round(m.b - m.a);
  $('#clip-len').textContent = len > 1800 ? 'Too long: 30 minutes at most' : len > 0 ? fmtTime(len) : '';
  $('#clip-save').disabled = clipSaving || len < 1 || len > 1800;
}
setInterval(() => { if (clipMark) renderClip(); }, 1000); // live TV moves on, so its times do too

function openClip() {
  if (!tv.playlist) return;
  const a = position();
  clipMark = { a, b: Math.min(a + 30, clipLimit()) };
  if (clipMark.b < a + 1) clipMark.a = Math.max(0, clipMark.b - 30);
  clipBar.hidden = false;
  renderClip();
}

function closeClip() { clipBar.hidden = true; clipMark = null; }

$('#rw-clip').addEventListener('click', () => (clipBar.hidden ? openClip() : closeClip()));
$('#clip-cancel').addEventListener('click', closeClip);
$('#clip-a').addEventListener('click', () => {
  clipMark.a = position();
  if (clipMark.b < clipMark.a + 1) clipMark.b = Math.min(clipMark.a + 30, clipLimit());
  renderClip();
});
$('#clip-b').addEventListener('click', () => { clipMark.b = position(); renderClip(); });
$('#clip-save').addEventListener('click', async () => {
  if (!clipMark) return;
  const { a, b } = clipMark;
  const body = tv.rec ? { id: tv.rec.id, from: a, to: b, title: tv.rec.title, pin: sessionStorage.getItem('signalhop.pin') || '' }
    : { session: tv.playlist.split('/')[2], from: edge() - a, to: edge() - b };
  clipSaving = true;
  renderClip();
  toast('clip', 'Making the clip…', 'info');
  let failed = null;
  try {
    const r = await postJSON('/api/clip', body);
    closeClip();
    toast('clip', `Clip saved (${Math.round(r.length)} s). It is in Recordings.`, 'info', ['Save to phone', () => download(r.id)], true);
    loadDVR();
  } catch (e) { failed = e; }
  clipSaving = false;
  if (clipMark) renderClip();
  if (failed) {
    toast('clip', failed.message);
    askPin(failed, () => $('#clip-save').click());
  }
});
