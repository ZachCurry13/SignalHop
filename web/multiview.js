'use strict';
// Multiview: several channels side by side, one tuner each (a channel already
// watched or recorded shares its tuner). One picture has sound; captions per picture.
const mv = { on: false, tiles: [] };
const MV_MAX = 4;

function mvActive() { return mv.on; }

function mvStopTile(t) {
  t.token++;
  if (t.hls) { t.hls.destroy(); t.hls = null; }
  t.video.removeAttribute('src');
  t.video.load();
  stop(t.session);
  t.session = null;
}

function mvApply(t) {
  t.video.muted = !t.sound;
  const cc = [...t.video.textTracks].find((x) => x.kind === 'captions' || x.kind === 'subtitles');
  for (const x of t.video.textTracks) x.mode = t.cc && x === cc ? 'showing' : 'hidden';
  t.el.classList.toggle('sound', t.sound);
  t.soundBtn.textContent = t.sound ? '🔊' : '🔇';
  t.soundBtn.setAttribute('aria-pressed', t.sound ? 'true' : 'false');
  t.ccBtn.setAttribute('aria-pressed', t.cc ? 'true' : 'false');
}

async function mvTune(t, num) {
  const token = ++t.token;
  if (t.hls) { t.hls.destroy(); t.hls = null; }
  t.channel = num;
  t.pick.value = num;
  t.note.textContent = 'Tuning ' + num + '…';
  t.note.hidden = false;
  try {
    const res = await postJSON('/api/play', { session: t.session, channel: num, quality: 'mobile', audio: 0, pin: sessionStorage.getItem('signalhop.pin') || '' });
    if (token !== t.token) { stop(res.session); return; }
    t.session = res.session;
    if (window.Hls && Hls.isSupported()) {
      t.hls = new Hls({ liveSyncDurationCount: 2 });
      t.hls.on(Hls.Events.ERROR, (_, d) => {
        if (d.fatal && token === t.token) { t.note.textContent = 'The stream stopped. Pick the channel again to retry.'; t.note.hidden = false; }
      });
      t.hls.loadSource(res.playlist);
      t.hls.attachMedia(t.video);
    } else {
      t.video.src = res.playlist;
    }
    mvApply(t);
    t.video.play().catch(() => {});
  } catch (e) {
    if (token === t.token) { t.note.textContent = e.message; askPin(e, () => mvTune(t, num)); }
  }
}

function mvChip(label, title, fn) {
  const b = el('button', 'chip', label);
  b.type = 'button';
  b.title = title;
  b.setAttribute('aria-label', title);
  b.addEventListener('click', fn);
  return b;
}

function mvTile(num, sound) {
  const t = { channel: num, sound, cc: ccOn, session: null, hls: null, token: 0 };
  t.el = el('div', 'mv-tile');
  t.video = document.createElement('video');
  t.video.playsInline = true;
  t.video.addEventListener('playing', () => { t.note.hidden = true; });
  t.video.textTracks.addEventListener('addtrack', () => mvApply(t));
  t.note = el('p', 'mv-note');
  t.pick = document.createElement('select');
  t.pick.className = 'chip mv-pick';
  t.pick.setAttribute('aria-label', 'Channel');
  t.pick.append(...orderedChannels().map((c) => new Option(`${c.GuideNumber} ${c.GuideName}`, c.GuideNumber)));
  t.pick.addEventListener('change', () => mvTune(t, t.pick.value));
  t.soundBtn = mvChip('🔇', 'Sound from this picture', () => { for (const x of mv.tiles) x.sound = x === t; mv.tiles.forEach(mvApply); });
  t.ccBtn = mvChip('CC', 'Captions on this picture', () => { t.cc = !t.cc; mvApply(t); });
  const bar = el('div', 'mv-bar');
  bar.append(t.pick, t.soundBtn, t.ccBtn,
    mvChip('⤢', 'Watch only this channel', () => mvExit(t.channel)),
    mvChip('✕', 'Close this picture', () => mvClose(t)));
  t.el.append(t.video, t.note, bar);
  return t;
}

function mvRender() {
  const grid = $('#mv-grid');
  const items = mv.tiles.map((t) => t.el);
  if (mv.tiles.length < Math.min(MV_MAX, tunerTotal)) {
    const add = el('button', 'mv-tile mv-add');
    add.type = 'button';
    add.append(el('b', null, '+'), el('span', null, 'Add channel'));
    add.addEventListener('click', () => {
      const used = new Set(mv.tiles.map((x) => x.channel));
      const next = orderedChannels().find((c) => !used.has(c.GuideNumber)) || orderedChannels()[0];
      const t = mvTile(next.GuideNumber, false);
      mv.tiles.push(t);
      mvRender();
      mvTune(t, next.GuideNumber);
    });
    items.push(add);
  }
  grid.dataset.n = items.length;
  grid.replaceChildren(...items);
}

function mvClose(t) {
  mvStopTile(t);
  mv.tiles = mv.tiles.filter((x) => x !== t);
  if (!mv.tiles.length) { mvExit(null); return; }
  if (t.sound) { mv.tiles[0].sound = true; mvApply(mv.tiles[0]); }
  mvRender();
}

// mvPick puts a channel from the channel list into the picture that has sound.
function mvPick(num) {
  const t = mv.tiles.find((x) => x.sound) || mv.tiles[0];
  if (t) mvTune(t, num);
}

function mvEnter() {
  const num = current || localStorage.getItem('signalhop.last') || (orderedChannels()[0] || {}).GuideNumber;
  if (!num) return;
  teardownPlayer();
  stopRewind();
  stop(session);
  session = null;
  current = null;
  mv.on = true;
  $('#stage').hidden = true;
  $('#multiview').hidden = false;
  $('#mv-btn').setAttribute('aria-pressed', 'true');
  const t = mvTile(num, true);
  mv.tiles = [t];
  mvRender();
  mvTune(t, num);
}

function mvExit(num) {
  const keep = num || (mv.tiles.find((x) => x.sound) || {}).channel;
  mv.tiles.forEach(mvStopTile);
  mv.tiles = [];
  mv.on = false;
  $('#multiview').hidden = true;
  $('#stage').hidden = false;
  $('#mv-btn').setAttribute('aria-pressed', 'false');
  if (keep) play(keep);
}

$('#mv-btn').addEventListener('click', () => (mv.on ? mvExit(null) : mvEnter()));
window.addEventListener('pagehide', () => mv.tiles.forEach((t) => stop(t.session)));
