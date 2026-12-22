'use strict';
// Channel list: favorites first, hidden channels left out, now-playing from the guide.
// Favorites, hidden channels and the last channel are kept in this browser only.
const list = $('#channels');
let channels = [];
let guideData = {};
let guideAt = 0; // when it was last asked for
let logos = {}; // GuideNumber -> channel logo (guide.go)

// pic makes a guide picture; it closes up if the picture fails to load.
function pic(src, cls) {
  const i = document.createElement('img');
  i.className = cls; i.src = src; i.alt = ''; i.loading = 'lazy'; i.referrerPolicy = 'no-referrer';
  i.addEventListener('error', () => i.remove());
  return i;
}
let showHidden = false;
let search = '';      // text typed in the search box
const favs = new Set(JSON.parse(localStorage.getItem('signalhop.favs') || '[]'));
const hidden = new Set(JSON.parse(localStorage.getItem('signalhop.hidden') || '[]'));

function saveSet(key, set) {
  if (typeof syncProfile === 'function' && profileName) { syncProfile(); return; } // a person's own list (profiles.js)
  localStorage.setItem(key, JSON.stringify([...set]));
}

function clock(unix) {
  return new Date(unix * 1000).toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' });
}

// orderedChannels is the list as shown: favorites, then the rest.
function orderedChannels() {
  const vis = channels.filter((c) => (showHidden || !hidden.has(c.GuideNumber)) && matches(c));
  return [...vis.filter((c) => favs.has(c.GuideNumber)), ...vis.filter((c) => !favs.has(c.GuideNumber))];
}

// matches checks the search box against number, name and the show on now.
function matches(c) {
  if (!search) return true;
  const now = (guideData[c.GuideNumber] || [])[0];
  return [c.GuideNumber, c.GuideName, now && now.title].some((s) => s && s.toLowerCase().includes(search));
}

function groupLabel(text) {
  const p = document.createElement('p');
  p.className = 'group';
  p.textContent = text;
  return p;
}

function channelItem(c) {
  const num = c.GuideNumber;
  const item = document.createElement('div');
  item.className = 'channel-item' + (hidden.has(num) ? ' is-hidden' : '');

  const b = document.createElement('button');
  b.type = 'button';
  b.className = 'channel';
  b.dataset.num = num;
  const n = document.createElement('span');
  n.className = 'num';
  n.textContent = num;
  const info = document.createElement('span');
  info.className = 'info';
  const name = document.createElement('span');
  name.className = 'name';
  name.textContent = c.GuideName;
  info.append(name);
  const now = (guideData[num] || [])[0];
  if (now) {
    const line = document.createElement('span');
    line.className = 'now';
    const next = (guideData[num] || [])[1];
    line.textContent = `${now.title} · until ${clock(now.end)}` + (next ? ` · next: ${next.title}` : '');
    const bar = document.createElement('span');
    bar.className = 'prog';
    const fill = document.createElement('i');
    fill.style.width = Math.max(0, Math.min(100, (Date.now() / 1000 - now.start) / (now.end - now.start) * 100)) + '%';
    bar.append(fill);
    info.append(line, bar);
  }
  b.append(n, ...(logos[num] ? [pic(logos[num], 'logo')] : []), info);
  b.addEventListener('click', () => play(num));
  b.addEventListener('contextmenu', (e) => { e.preventDefault(); toggleHidden(c); });
  let press; // press and hold on phones, where there is no right-click
  b.addEventListener('touchstart', () => { press = setTimeout(() => toggleHidden(c), 700); }, { passive: true });
  for (const ev of ['touchend', 'touchmove', 'touchcancel']) b.addEventListener(ev, () => clearTimeout(press));

  if (hidden.has(num)) { // shown because the list's "Show" link was tapped
    const un = document.createElement('button');
    un.type = 'button';
    un.className = 'icon-btn unhide';
    un.textContent = 'Unhide';
    un.setAttribute('aria-label', 'Unhide ' + c.GuideName);
    un.addEventListener('click', () => toggleHidden(c));
    item.append(b, un);
    return item;
  }
  const star = document.createElement('button');
  star.type = 'button';
  star.className = 'star' + (favs.has(num) ? ' on' : '');
  star.textContent = favs.has(num) ? '★' : '☆';
  star.setAttribute('aria-pressed', favs.has(num) ? 'true' : 'false');
  star.setAttribute('aria-label', 'Favorite ' + c.GuideName);
  star.addEventListener('click', () => {
    favs.has(num) ? favs.delete(num) : favs.add(num);
    saveSet('signalhop.favs', favs);
    renderChannels();
  });
  item.append(b, star);
  return item;
}

function toggleHidden(c) {
  const num = c.GuideNumber;
  if (hidden.has(num)) {
    hidden.delete(num);
  } else if (confirm(`Hide ${num} ${c.GuideName}? To bring it back, tap "hidden · Show" at the bottom of the channel list.`)) {
    hidden.add(num);
  } else {
    return;
  }
  saveSet('signalhop.hidden', hidden);
  renderChannels();
}

function renderChannels() {
  if (!channels.length) {
    list.innerHTML = '<p class="empty">No channels yet. Run a scan in ⚙ Settings → Tuner and channels → Scan for channels.</p>';
    return;
  }
  const shown = orderedChannels();
  const fav = shown.filter((c) => favs.has(c.GuideNumber));
  const rest = shown.filter((c) => !favs.has(c.GuideNumber));
  const nHidden = channels.filter((c) => hidden.has(c.GuideNumber)).length;
  const nodes = [];
  if (fav.length) nodes.push(groupLabel('Favorites'), ...fav.map(channelItem));
  const label = (fav.length ? 'All channels' : 'Channels') + (search ? ` · ${shown.length} match` : '');
  nodes.push(groupLabel(label), ...rest.map(channelItem));
  if (nHidden) { // the way back to hidden channels, where people look for it: under the list
    const note = document.createElement('p');
    note.className = 'hidden-note';
    const link = document.createElement('button');
    link.type = 'button';
    link.className = 'link-btn';
    link.textContent = showHidden ? 'Hide them again' : 'Show';
    link.addEventListener('click', () => { showHidden = !showHidden; renderChannels(); });
    note.append(`${nHidden} hidden · `, link);
    nodes.push(note);
  }
  list.replaceChildren(...nodes);
  markCurrent();
}

// warmNext asks for the next favorite to be kept ready (ready_api.go; off unless turned on).
function warmNext(num) {
  const list = orderedChannels().filter((c) => favs.has(c.GuideNumber));
  const i = list.findIndex((c) => c.GuideNumber === num);
  const next = list[(i + 1) % list.length];
  if (next && next.GuideNumber !== num) postJSON('/api/ready', { channel: next.GuideNumber, quality }).catch(() => {});
}

function markCurrent() {
  for (const b of list.querySelectorAll('.channel')) {
    b.setAttribute('aria-current', b.dataset.num === current ? 'true' : 'false');
  }
}

// stepChannel moves up (-1) or down (+1) the list as shown.
function stepChannel(dir) {
  const shown = orderedChannels();
  if (!shown.length) return;
  const i = shown.findIndex((c) => c.GuideNumber === current);
  const next = shown[(i < 0 ? 0 : i + dir + shown.length) % shown.length];
  play(next.GuideNumber);
  list.querySelector(`.channel[data-num="${next.GuideNumber}"]`)?.scrollIntoView({ block: 'nearest' });
}

async function loadChannels(refresh) {
  try {
    const res = await api('/api/channels' + (refresh ? '?refresh=1' : ''));
    channels = res.channels || [];
    renderChannels();
    if (res.warning) showOverlay({ message: res.warning, warning: true });
    const last = localStorage.getItem('signalhop.last');
    if (!current && !session && channels.some((c) => c.GuideNumber === last)) play(last); // reopen the last channel
    loadGuide();
  } catch (e) {
    list.innerHTML = '';
    const p = document.createElement('p');
    p.className = 'empty';
    p.textContent = 'Could not load channels: ' + e.message;
    list.append(p);
    if (/No HDHomeRun found/i.test(e.message)) openTuner();
  }
}

async function loadGuide() {
  guideAt = Date.now();
  try {
    guideData = (await api('/api/guide')) || {};
    logos = (await api('/api/guide/logos').catch(() => null)) || {};
    renderChannels();
  } catch { /* the guide is optional */ }
}

$('#search').addEventListener('input', (e) => { search = e.target.value.trim().toLowerCase(); renderChannels(); });
loadChannels(false);
setInterval(() => { if (guideDue(guideData, guideAt)) loadGuide(); }, 15000);
