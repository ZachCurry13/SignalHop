'use strict';
// TV remote mode: the guide grid (GUIDE) and the small choice menu. Old-browser JavaScript.
// Channels down the side, two hours across; about two days ahead come from /api/guide/ahead.
var HALF = 1800, SPAN = 4 * HALF;
var grid = { ahead: null, loadedAt: 0, row: 0, top: 0, from: 0, t: 0 };
var menu = { at: 0, items: [] };

function halfHour(t) { return Math.floor(t / HALF) * HALF; }
function shows(num) { return (grid.ahead && grid.ahead[num]) || guide[num] || []; }
function showAt(num, t) { return shows(num).filter(function (p) { return p.start <= t && p.end > t; })[0]; }
function rowsShown() { return Math.max(1, Math.floor($('g-rows').clientHeight / 56)); }

function openGuide() {
  var list = shown(), now = Date.now() / 1000;
  grid.row = Math.max(0, list.map(function (c) { return c.GuideNumber; }).indexOf(current));
  grid.from = halfHour(now);
  grid.t = now;
  $('grid').hidden = false;
  grid.top = Math.max(0, grid.row - 2);
  showTonight();
  refreshGrid();
  api('/api/dvr').then(function (d) { dvr = d; refreshGrid(); }).catch(function () {}); // recordings set on a phone
  if (Date.now() - grid.loadedAt > 30 * 60000) {
    $('g-detail').textContent = 'Loading two days of guide…';
    api('/api/guide/ahead').then(function (g) { grid.ahead = g; grid.loadedAt = Date.now(); refreshGrid(); }).catch(function (e) { toast(e.message); });
  }
}
function closeGuide() { $('grid').hidden = true; }

function refreshGrid() {
  if ($('grid').hidden) return;
  var list = shown(), n = rowsShown(), now = Date.now() / 1000, to = grid.from + SPAN;
  grid.row = Math.max(0, Math.min(grid.row, list.length - 1));
  if (grid.row < grid.top) grid.top = grid.row;
  if (grid.row >= grid.top + n) grid.top = grid.row - n + 1;
  var head = $('g-head');
  head.innerHTML = '';
  for (var h = 0; h < 4; h++) {
    var s = document.createElement('span');
    s.textContent = (h === 0 ? new Date(grid.from * 1000).toLocaleDateString([], { weekday: 'short' }) + ' ' : '') + clock(grid.from + h * HALF);
    head.appendChild(s);
  }
  var rows = $('g-rows'), focused = null;
  rows.innerHTML = '';
  list.slice(grid.top, grid.top + n).forEach(function (c, i) {
    var row = document.createElement('div'), label = document.createElement('div'), cells = document.createElement('div');
    row.className = 'row';
    label.className = 'rch';
    label.textContent = c.GuideNumber + ' ' + c.GuideName;
    if (logos[c.GuideNumber]) label.insertBefore(tvPic(logos[c.GuideNumber], 'logo'), label.firstChild);
    cells.className = 'shows';
    var mine = grid.top + i === grid.row;
    shows(c.GuideNumber).forEach(function (p) {
      if (p.end <= grid.from || p.start >= to) return;
      var a = Math.max(p.start, grid.from), b = Math.min(p.end, to), cell = document.createElement('div');
      cell.className = 'cell' + (p.start <= now && p.end > now ? ' now' : '') + (planOf(c.GuideNumber, p.start) ? ' rec' : '');
      cell.style.left = ((a - grid.from) / SPAN * 100) + '%';
      cell.style.width = ((b - a) / SPAN * 100) + '%';
      cell.textContent = p.title;
      if (mine && p.start <= grid.t && p.end > grid.t) { cell.className += ' focus'; focused = p; }
      cells.appendChild(cell);
    });
    if (mine && !focused) label.className += ' focus';
    row.appendChild(label);
    row.appendChild(cells);
    rows.appendChild(row);
  });
  detail(list[grid.row], focused);
}
// tvPic makes a guide picture that closes up if it fails to load.
function tvPic(src, cls) {
  var i = document.createElement('img');
  i.className = cls; i.src = src; i.alt = '';
  i.onerror = function () { if (i.parentNode) i.parentNode.removeChild(i); };
  return i;
}
function detail(c, p) {
  var d = $('g-detail');
  d.innerHTML = '';
  if (!c) { d.textContent = 'No channels.'; return; }
  if (p && p.image) d.appendChild(tvPic(p.image, 'show-pic'));
  var j = p && planOf(c.GuideNumber, p.start);
  var b = document.createElement('b'), small = document.createElement('small');
  b.textContent = p ? p.title + (p.episodeTitle ? ': ' + p.episodeTitle : '') : 'No guide here';
  d.appendChild(b);
  d.appendChild(document.createTextNode(' · ' + c.GuideNumber + ' ' + c.GuideName + (p ? ' · ' + clock(p.start) + ' – ' + clock(p.end) : '') + (j ? j.status === 'recording' ? ' · ● Recording now' : ' · ● Will be recorded' : '')));
  var about = p && p.synopsis || '';
  if (about.length > 160) about = about.slice(0, 157) + '…'; // leaves room for the line about the buttons
  small.textContent = (about ? about + ' · ' : '') + 'OK: watch or record · REC: ' + (j ? 'stop or cancel' : 'record') + ' · BACK: close';
  d.appendChild(document.createElement('br'));
  d.appendChild(small);
}

// gridKey handles a remote key while the guide is open.
function gridKey(k) {
  var list = shown(), c = list[grid.row], now = Date.now() / 1000;
  var p = c && showAt(c.GuideNumber, grid.t);
  if (k === 'back' || k === 'guide') { closeGuide(); return; }
  if (k === 'up') grid.row--;
  if (k === 'down') grid.row++;
  if (k === 'pageup' || k === 'chup') grid.row -= rowsShown();
  if (k === 'pagedown' || k === 'chdown') grid.row += rowsShown();
  if (k === 'left') grid.t = Math.max(now, p ? p.start - 60 : grid.t - HALF);
  if (k === 'right') grid.t = p ? p.end : grid.t + HALF;
  if (grid.t < grid.from) grid.from = Math.max(halfHour(now), halfHour(grid.t));
  while (grid.t >= grid.from + SPAN) grid.from += HALF;
  if (k === 'rec' && p) record(c.GuideNumber, p.start, p.title);
  if (k === 'ok' && c) {
    if (!p || p.start <= now) { play(c.GuideNumber); closeGuide(); return; }
    if (planOf(c.GuideNumber, p.start)) { record(c.GuideNumber, p.start, p.title); return; }
    var items = [{ label: '● Record this show', fn: function () { record(c.GuideNumber, p.start, p.title); } }];
    if (p.seriesId && (p.filter || []).indexOf('Movies') < 0) items.push({ label: '● Record new episodes of the series', fn: function () {
      if (dvr.enabled === false) { tell(RECORDING_OFF); return; }
      api('/api/dvr/rules', { kind: 'series', seriesId: p.seriesId, newOnly: true }).then(function (d) { dvr = d; refreshGrid(); tell('● New episodes of ' + p.title + ' will be recorded. Red dots mark them in the guide.'); })
        .catch(function (e) { tell('Not recorded: ' + e.message); });
    } });
    items.push({ label: 'Cancel', fn: function () {} });
    choose(p.title + ' · ' + clock(p.start), items);
    return;
  }
  grid.row = Math.max(0, Math.min(grid.row, list.length - 1));
  refreshGrid();
}

// --- a small menu of choices, moved with ▲▼ and picked with OK ---
function choose(title, items) {
  menu = { at: 0, items: items };
  $('m-title').textContent = title;
  var box = $('m-items');
  box.innerHTML = '';
  items.forEach(function (it) { box.appendChild(item(it.label, '', function () { $('menu').hidden = true; it.fn(); })); });
  $('menu').hidden = false;
  markMenu();
}
function markMenu() {
  [].forEach.call($('m-items').children, function (b, i) { b.classList.toggle('focus', i === menu.at); });
}
function menuKey(k) {
  if (k === 'back') { $('menu').hidden = true; return; }
  if (k === 'ok') { $('m-items').children[menu.at].click(); return; }
  if (k === 'up') menu.at = Math.max(0, menu.at - 1);
  if (k === 'down') menu.at = Math.min(menu.items.length - 1, menu.at + 1);
  markMenu();
}
