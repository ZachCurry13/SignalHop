'use strict';
// Live captions made by AI (live_captions.go) for a channel that sends none: the newest
// words, about 10 seconds behind the picture. CC shows when AI captions are set up.
const liveAIReady = () => aiState.captions && (aiState.local ? aiState.builtin && aiState.builtin.model : aiState.whisper);
const liveCC = () => !tv.rec && !!session && !captionTrack() && !!liveAIReady();
api('/api/ai').then((v) => { aiState = v; applyCaptions(); }).catch(() => {});

setInterval(async () => {
  applyCaptions(); // the channel may have changed
  if (!ccOn || document.hidden || !liveCC()) return;
  const box = $('#cues');
  try {
    const r = await api('/api/live/captions?session=' + encodeURIComponent(session));
    const text = r.lines && r.lines.length ? r.lines.join('\n') : r.note;
    box.hidden = !text;
    box.textContent = text || '';
  } catch (e) { box.hidden = false; box.textContent = e.message; }
}, 2000);
