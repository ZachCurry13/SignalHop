'use strict';
// TV remote mode: the side panel, with the channel list (favorites first) or recordings,
// and buttons for the guide, recordings, help and leaving TV mode. Old-browser JavaScript.
var favs = JSON.parse(localStorage.getItem('signalhop.favs') || '[]');
var hiddenChs = JSON.parse(localStorage.getItem('signalhop.hidden') || '[]');
var side = { view: 'channels', favOnly: false, zone: 'list', at: 0 };

function shown() {
  var vis = channels.filter(function (c) { return hiddenChs.indexOf(c.GuideNumber) < 0; });
  var f = vis.filter(function (c) { return favs.indexOf(c.GuideNumber) >= 0; });
  return side.favOnly ? f : f.concat(vis.filter(function (c) { return favs.indexOf(c.GuideNumber) < 0; }));
}
function item(title, sub, onPick, on) {
  var b = document.createElement('button');
  b.type = 'button';
  b.className = 'ch' + (on ? ' on' : '');
  b.textContent = title;
  var s = document.createElement('small');
  s.textContent = sub || ' ';
  b.appendChild(s);
  b.addEventListener('click', onPick);
  return b;
}
function group(text) { var p = document.createElement('p'); p.className = 'group'; p.textContent = text; return p; }

function refreshList() { if (side.view === 'channels') renderChannels(); }
function renderChannels() {
  var list = $('list'), all = shown();
  list.innerHTML = '';
  if (side.favOnly) list.appendChild(group('Favorites only · FAV shows all'));
  all.forEach(function (c, i) {
    var fav = favs.indexOf(c.GuideNumber) >= 0;
    if (!side.favOnly && i === 0 && fav) list.appendChild(group('Favorites'));
    if (!side.favOnly && i > 0 && favs.indexOf(all[i - 1].GuideNumber) >= 0 && !fav) list.appendChild(group('All channels'));
    list.appendChild(item(c.GuideNumber + '  ' + c.GuideName, nowLine(c.GuideNumber), function () { play(c.GuideNumber); closeSide(); }, c.GuideNumber === current));
  });
  if (!all.length) list.appendChild(group(side.favOnly ? 'No favorites yet: star channels on the full page.' : 'No channels. Run a channel scan from the full page.'));
  mark();
}
function renderRecordings() {
  api('/api/dvr').then(function (d) {
    dvr = d;
    if (side.view !== 'recordings') return; // closed or changed while this loaded
    var list = $('list');
    list.innerHTML = '';
    list.appendChild(group('Recordings · Back returns to channels'));
    var done = (d.jobs || []).filter(function (j) { return j.status === 'done' || (j.raw && (j.status === 'recording' || j.status === 'processing')); }).reverse();
    var part = done.filter(function (j) { return j.position > 30 && !j.watched; });
    if (part.length) { // Continue watching first, then everything
      list.appendChild(group('Continue watching'));
      part.slice(0, 5).forEach(function (j) {
        list.appendChild(item(j.title + (j.episodeNumber ? ' · ' + j.episodeNumber : ''), 'resumes at ' + Math.round(j.position / 60) + ' min', function () { playRecording(j); closeSide(); }));
      });
      list.appendChild(group('All recordings'));
    }
    done.forEach(function (j) {
      var when = new Date(j.start * 1000).toLocaleString([], { weekday: 'short', month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' });
      list.appendChild(item(j.title + (j.episodeNumber ? ' · ' + j.episodeNumber : ''), (/^Clips\//.test(j.file) ? '✂ Clip · ' : '') + when + (j.status === 'recording' ? ' · ● recording now' : j.position > 30 ? ' · resumes' : ''), function () { playRecording(j); closeSide(); }));
    });
    if (!done.length) list.appendChild(group(d.enabled ? 'Nothing recorded yet.' : 'Recording is off on this SignalHop.'));
    side.at = 0;
    mark();
  }).catch(function (e) { toast(e.message); });
}

function openSide(view) {
  side.view = view;
  side.zone = 'list';
  $('side').hidden = false;
  if (view === 'recordings') { renderRecordings(); return; }
  renderChannels();
  side.at = Math.max(0, targets().map(function (b) { return b.classList.contains('on'); }).indexOf(true));
  mark();
}
function closeSide() { $('side').hidden = true; side.view = 'channels'; }
function toggleFav() { side.favOnly = !side.favOnly; openSide('channels'); }

// --- moving with the remote ---
function targets() { return [].slice.call(document.querySelectorAll(side.zone === 'bar' ? '.tvbtn' : '#list .ch')); }
function mark() {
  [].forEach.call(document.querySelectorAll('#side .focus'), function (e) { e.classList.remove('focus'); });
  var t = targets();
  if (!t.length || $('side').hidden) return;
  side.at = Math.max(0, Math.min(side.at, t.length - 1));
  t[side.at].classList.add('focus');
  if (side.zone === 'list') { // kept in the middle, so what comes next shows too
    var list = $('list'), b = t[side.at].getBoundingClientRect();
    list.scrollTop += (b.top + b.bottom) / 2 - list.getBoundingClientRect().top - list.clientHeight / 2;
  }
}
// sideKey handles a remote key while the panel is open.
function sideKey(k) {
  if (k === 'back') { if (side.view !== 'channels') openSide('channels'); else closeSide(); return; }
  if (k === 'ok') { var t = targets()[side.at]; if (t) t.click(); return; }
  if (side.zone === 'bar') {
    // the buttons are a rail beside the list (tv.css)
    if (k === 'up') side.at--;
    if (k === 'down') side.at++;
    if (k === 'right') { side.zone = 'list'; side.at = 0; }
  } else {
    if (k === 'left') { side.zone = 'bar'; side.at = 0; }
    if (k === 'up') side.at--;
    if (k === 'down') side.at++;
    if (k === 'chup') side.at -= 6; // CH/PAGE pages through the list
    if (k === 'chdown') side.at += 6;
  }
  mark();
}

$('t-guide').addEventListener('click', function () { closeSide(); openGuide(); });
$('t-recordings').addEventListener('click', function () { openSide('recordings'); });
$('t-help').addEventListener('click', function () { closeSide(); $('help').hidden = false; });
$('t-exit').addEventListener('click', function () { localStorage.setItem('signalhop.tv', '0'); location.href = '/'; });

// Reminders set on a phone or computer (remind.js): announced here too.
function remindTV() {
  checkReminders(function (text, ch) {
    var t = text + ' · type ' + ch + ' to watch';
    toast(t, true);
    setTimeout(function () { if ($('toast').textContent === t) toast(''); }, 60000);
  });
}
setTimeout(remindTV, 5000); // soon after the TV app opens, then every minute
setInterval(remindTV, 60000);

// Where a recording stopped, so Recordings and the page can resume it (every 15 seconds while playing).
setInterval(function () {
  if (!live.rec || video.paused || clockWas === null) return;
  api('/api/dvr/jobs/' + live.rec.id + '/position', { position: Math.round(recTime()) }).catch(function () {});
}, 15000);
