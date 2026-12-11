'use strict';
// TV: AI captions of live TV for a channel that sends none (live_captions.go), about
// 10 seconds behind the picture. CC turns them on and off. Old-browser JavaScript.
function liveCCOK() {
  var a = aiState, t = video.textTracks && video.textTracks[0];
  return !live.rec && !!session && !t && !!a.captions && !!(a.local ? a.builtin && a.builtin.model : a.whisper);
}
setInterval(function () {
  if (!cuesOn || !liveCCOK()) return;
  api('/api/live/captions?session=' + encodeURIComponent(session)).then(function (r) {
    var text = r.lines && r.lines.length ? r.lines.join('\n') : r.note, box = $('cues');
    box.hidden = !text;
    box.innerHTML = '';
    var s = document.createElement('span');
    s.textContent = text || '';
    box.appendChild(s);
  }).catch(function () {});
}, 2000);
