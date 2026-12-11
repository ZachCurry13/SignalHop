'use strict';
// Captions of a recording, from its caption file, drawn over the picture: the broadcast's
// own, or ones made by AI. The time comes from rewind.js's position(), which knows where
// in the recording playback is.
let recCues = [];

async function loadCues(rec) {
  recCues = [];
  try { recCues = await api(`/api/dvr/jobs/${rec.id}/cues`); } catch { /* no captions */ }
  applyCaptions();
}

setInterval(() => {
  if (ccOn && typeof liveCC === 'function' && liveCC()) return; // livecc.js draws them
  const box = $('#cues');
  if (!recCues.length || !ccOn || !tv.rec || video.paused) { box.hidden = true; return; }
  const t = position();
  const c = recCues.find((x) => x.s <= t && x.e > t);
  box.hidden = !c;
  if (c && box.textContent !== c.t) box.textContent = c.t;
}, 250);
