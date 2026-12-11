'use strict';
// TV remote mode: the smart guide (✨ Ask, tonight's picks) and recordings' captions.
// Old-browser JavaScript (webOS 4 has Chrome 53).
var aiState = {}, cues = [], cuesOn = localStorage.getItem('signalhop.cc') === '1';

function smart() { return aiState.guide && aiState.model; }
api('/api/ai').then(function (v) { aiState = v; $('t-ask').hidden = !smart(); }).catch(function () {});

// --- ✨ Ask: the TV's on-screen keyboard opens on the text box ---
function openAsk() {
  if (!smart()) { toast('The smart guide is off. Switch it on in ⚙ Settings → AI on a phone or computer.'); return; }
  closeSide();
  closeGuide();
  $('ask').hidden = false;
  $('ask-q').value = '';
  $('ask-q').focus();
}
function closeAsk() { $('ask').hidden = true; $('ask-q').blur(); }
function runAsk() {
  var q = $('ask-q').value.replace(/^\s+|\s+$/g, '');
  if (q.length < 3) return;
  closeAsk();
  toast('✨ Asking…', true);
  api('/api/ai/ask?q=' + encodeURIComponent(q)).then(function (r) {
    toast('');
    openSide('channels');
    side.view = 'ask';
    var list = $('list'), now = Date.now() / 1000;
    list.innerHTML = '';
    list.appendChild(group('✨ ' + q + ' · Back returns to channels'));
    (r.found || []).forEach(function (f) {
      f.airings.slice(0, 3).forEach(function (a) {
        var on = a.start <= now, c = channel(a.channel);
        var when = on ? 'On now' : new Date(a.start * 1000).toLocaleString([], { weekday: 'short', hour: 'numeric', minute: '2-digit' });
        list.appendChild(item(f.title, when + ' · ' + a.channel + (c ? ' ' + c.GuideName : ''), function () {
          if (on) { play(a.channel); closeSide(); return; }
          choose(f.title + ' · ' + when, [{ label: '● Record this show', fn: function () { record(a.channel, a.start, f.title); } }, { label: 'Cancel', fn: function () {} }]);
        }));
      });
    });
    if (!(r.found || []).length) list.appendChild(group('Nothing found in the next two days.'));
    side.at = 0;
    mark();
  }).catch(function (e) { toast(e.message); });
}
$('t-ask').addEventListener('click', openAsk);
$('ask-q').addEventListener('keydown', function (e) {
  if (e.keyCode === 13) { e.preventDefault(); e.stopPropagation(); runAsk(); }
  if (e.keyCode === 461 || e.keyCode === 27) { e.preventDefault(); e.stopPropagation(); closeAsk(); }
});

// --- tonight's picks, above the guide grid ---
function showTonight() {
  var p = $('g-tonight');
  if (!smart()) { p.hidden = true; return; }
  var chs = favs.length ? favs : shown().slice(0, 15).map(function (c) { return c.GuideNumber; });
  api('/api/ai/tonight?ch=' + encodeURIComponent(chs.slice(0, 30).join(','))).then(function (r) {
    var picks = r.picks || [];
    p.hidden = !picks.length;
    p.textContent = '✨ Tonight: ' + picks.map(function (x) { return x.title + ' (' + x.channel + ', ' + clock(x.start) + ')'; }).join(' · ');
  }).catch(function () { p.hidden = true; });
}

// --- a recording's captions, drawn over the picture (CC turns them on and off) ---
function loadCues(rec) {
  cues = [];
  $('cues').hidden = true;
  if (!rec) return;
  api('/api/dvr/jobs/' + rec.id + '/cues').then(function (c) { cues = c || []; }).catch(function () {});
}
// Skip ad, intro or credits: shown while one plays, OK jumps past it.
var skipTo = null;
function marksIn(r) {
  var m = (r.ads || []).map(function (a) { return [a[0], a[1], 'Skip ad']; });
  if (r.intro) m.push([r.intro[0], r.intro[1], 'Skip intro']);
  if (r.credits) m.push([r.credits[0], r.credits[1], 'Skip credits']);
  return m;
}
function recTime() { return live.offset + live.shift + (Date.now() - live.since) / 1000 - 3; } // about 3 s of player buffer
function skipMark() { if (skipTo === null) return false; skip(skipTo - recTime()); skipTo = null; $('skip').hidden = true; return true; }
setInterval(function () {
  var t = recTime(), m = live.rec && !video.paused && marksIn(live.rec).filter(function (a) { return t >= a[0] && t < a[1] - 1; })[0];
  skipTo = m ? m[1] : null;
  $('skip').hidden = !m;
  if (m) $('skip').textContent = m[2] + ' ▸▸  OK';
}, 500);
setInterval(function () {
  if (cuesOn && liveCCOK()) return; // tv-livecc.js draws them
  var box = $('cues');
  if (!cues.length || !cuesOn || !live.rec || video.paused) { box.hidden = true; return; }
  var t = recTime();
  var c = cues.filter(function (x) { return x.s <= t && x.e > t; })[0];
  box.hidden = !c;
  if (c && box.textContent !== c.t) { box.innerHTML = ''; var s = document.createElement('span'); s.textContent = c.t; box.appendChild(s); }
}, 300);
