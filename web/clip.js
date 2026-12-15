'use strict';
// Clips: while watching live TV (what is still in the rewind buffer) or a saved
// recording, pick a start and an end on the picture and save that part as an MP4.
const clipBar = $('#clipbar');
let clipMark = null; // {a, b}: positions on the rewind bar's scale (see rewind.js position())

function clipLimit() { return tv.rec ? (tv.rec.length || edge()) : edge() - lag(); }
function clipLabel(x) { return tv.rec ? fmtTime(x) : '−' + fmtTime(edge() - x); }

function renderClip() {
  const m = clipMark;
  $('#clip-at').textContent = clipLabel(m.a);
  $('#clip-bt').textContent = clipLabel(m.b);
  const len = Math.round(m.b - m.a);
  $('#clip-len').textContent = len > 0 ? `${len} s` : '';
  $('#clip-save').disabled = len < 1 || len > 1800;
}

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
  const { a, b } = clipMark;
  const body = tv.rec ? { id: tv.rec.id, from: a, to: b, title: tv.rec.title } : { session: tv.playlist.split('/')[2], from: edge() - a, to: edge() - b };
  $('#clip-save').disabled = true;
  toast('clip', 'Making the clip…', 'info');
  try {
    const r = await postJSON('/api/clip', body);
    closeClip();
    toast('clip', `Clip saved (${Math.round(r.length)} s). It is in Recordings.`, 'info', ['Save to phone', () => {
      const link = el('a');
      link.href = `/api/dvr/jobs/${r.id}/download`;
      link.download = '';
      document.body.append(link);
      link.click();
      link.remove();
    }]);
    loadDVR();
  } catch (e) { toast('clip', e.message); renderClip(); }
});
