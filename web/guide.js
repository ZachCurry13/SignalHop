'use strict';
// Guide view: the next three hours on every channel; tapping a show plays its channel.
const guideDlg = $('#guide');
const span = 3 * 3600; // seconds shown
let guideFrom = 0;      // start of the grid (unix seconds); 0 means now
let ahead = null;       // two-day guide, loaded the first time a later time is picked

// Jump buttons: later today and tomorrow (the free guide reaches about two days ahead).
function guideJumps() {
  const at = (days, hour) => { const d = new Date(); d.setDate(d.getDate() + days); d.setHours(hour, 0, 0, 0); return d.getTime() / 1000; };
  const now = Date.now() / 1000;
  return [['Now', 0], ['Tonight', at(0, 19)], ['Tomorrow morning', at(1, 7)], ['Tomorrow afternoon', at(1, 13)], ['Tomorrow night', at(1, 19)]]
    .filter(([, t]) => t === 0 || t > now + 1800);
}

function pct(sec) { return (sec / span) * 100 + '%'; }

function guideRow(label, line) {
  const row = document.createElement('div');
  row.className = 'g-row';
  const ch = document.createElement('div');
  ch.className = 'g-ch';
  ch.textContent = label;
  row.append(ch, line);
  return row;
}

// showMenu offers watching or recording a show tapped in the guide.
function showMenu(c, p, anchor) {
  const menu = $('#show-menu');
  const now = Date.now() / 1000;
  const item = (text, fn) => {
    const b = el('button', null, text.replace(/^● /, ''));
    if (text.startsWith('● ')) b.prepend(el('span', 'rec-dot'));
    b.type = 'button';
    b.setAttribute('role', 'menuitem');
    b.addEventListener('click', async () => {
      menu.hidden = true;
      try { await fn(); } catch (e) { toast('rec', e.message); }
    });
    return b;
  };
  const head = el('div', 'h');
  head.append(el('b', null, p.title + (p.episodeNumber ? ' · ' + p.episodeNumber : '')),
    el('span', 'hint', `${c.GuideNumber} ${c.GuideName} · ${airDay(p.start)}–${clock(p.end)}`));
  if (p.episodeTitle) head.append(el('span', null, p.episodeTitle + (p.first ? ' · new' : '')));
  if (p.synopsis) head.append(el('p', 'synopsis', p.synopsis));
  if (p.image) head.prepend(pic(p.image, 'show-pic'));
  const items = [item(p.start <= now ? '▶ Watch now' : '▶ Watch this channel', () => { guideDlg.close(); play(c.GuideNumber); })];
  const rec = async (path, body, note) => {
    dvr = await postJSON(path, body);
    toast('rec', note, 'info', ['Recordings', () => { guideDlg.close(); openRecordings(); }]);
    openGuide();
  };
  if (dvr.enabled) {
    const job = planFor(c.GuideNumber, p.start);
    if (job) items.push(item(job.status === 'recording' ? '● Stop recording' : '● Cancel the recording', async () => { await unplan(job); openGuide(); }));
    else items.push(item('● Record this show', () => rec('/api/dvr/record', { channel: c.GuideNumber, start: p.start }, `${p.title} will be recorded.`)));
    if (p.seriesId && !(p.filter || []).includes('Movies')) { // a movie has an id too, but no episodes
      items.push(item('● Record series: new episodes', () => rec('/api/dvr/rules', { kind: 'series', seriesId: p.seriesId, newOnly: true }, `New episodes of ${p.title} will be recorded.`)));
      items.push(item('● Record series: all episodes', () => rec('/api/dvr/rules', { kind: 'series', seriesId: p.seriesId }, `All episodes of ${p.title} will be recorded, each once.`)));
    }
  }
  if (p.start > now) {
    const on = hasReminder(c.GuideNumber, p.start);
    items.push(item(on ? '🔕 Remove reminder' : '🔔 Remind me 10 minutes before', async () => {
      reminders = await postJSON('/api/reminders', { channel: c.GuideNumber, start: p.start, remove: on });
      toast('rec', on ? 'Reminder removed.' : `Every open SignalHop page and TV will say when ${p.title} is about to start.`, 'info');
    }));
  }
  items.push(item('Close', () => {}));
  menu.replaceChildren(head, ...items);
  guideDlg.append(menu); // inside the dialog, so it shows above it
  const box = anchor.getBoundingClientRect();
  const host = guideDlg.getBoundingClientRect();
  menu.style.left = Math.max(8, Math.min(box.left - host.left, host.width - 308)) + 'px'; // a show can start left of the screen
  menu.hidden = false; // shown first: its height decides where it fits on the screen
  const top = Math.min(box.bottom - host.top + 4, guideDlg.clientHeight - menu.offsetHeight - 8);
  menu.style.top = guideDlg.scrollTop + Math.max(8, top) + 'px';
  menu.querySelector('button').focus({ preventScroll: true });
}

async function openGuide() {
  if (!guideDlg.open) guideDlg.showModal();
  $('#show-menu').hidden = true;
  await Promise.all([loadGuide(), loadDVR(), loadReminders()]); // fresh data; the server caches the guide for 15 minutes
  if (guideFrom && !ahead) ahead = await api('/api/guide/ahead').catch(() => ({}));
  const src = guideFrom ? ahead : guideData;
  const now = Date.now() / 1000;
  const start = Math.floor((guideFrom || now) / 1800) * 1800; // on the half hour
  $('#guide-jumps').replaceChildren(...guideJumps().map(([label, t]) => {
    const b = btn(label, () => { guideFrom = t; endSearch(); openGuide(); });
    b.dataset.from = t;
    b.setAttribute('aria-pressed', String(guideFrom === t));
    return b;
  }));
  const head = document.createElement('div');
  head.className = 'g-line';
  for (let t = start; t < start + span; t += 1800) {
    const s = document.createElement('span');
    s.className = 'g-slot';
    s.style.left = pct(t - start);
    s.textContent = clock(t);
    head.append(s);
  }
  const rows = [guideRow('Channel', head)];
  rows[0].classList.add('g-head');
  for (const c of orderedChannels()) {
    const progs = (src[c.GuideNumber] || []).filter((p) => p.end > start && p.start < start + span);
    if (!progs.length) continue;
    const line = document.createElement('div');
    line.className = 'g-line';
    for (const p of progs) {
      const from = Math.max(p.start, start) - start;
      const to = Math.min(p.end, start + span) - start;
      const b = document.createElement('button');
      b.type = 'button';
      const planned = planFor(c.GuideNumber, p.start);
      b.className = 'g-prog' + (p.start <= now && p.end > now ? ' now' : '') + (planned ? ' rec' : '');
      b.style.left = pct(from);
      b.style.width = `calc(${pct(to - from)} - 2px)`;
      b.textContent = p.title;
      if (planned) b.prepend(el('span', 'rec-dot'));
      b.title = `${p.title} · ${clock(p.start)}–${clock(p.end)}`;
      b.addEventListener('click', (e) => showMenu(c, p, e.currentTarget));
      line.append(b);
    }
    if (now > start && now < start + span) line.append(Object.assign(el('span', 'g-now'), { style: `left:${pct(now - start)}` }));
    rows.push(guideRow(`${favs.has(c.GuideNumber) ? '★ ' : ''}${c.GuideNumber} ${c.GuideName}`, line));
  }
  $('#guide-grid').replaceChildren(...rows);
  $('#guide-note').textContent = rows.length > 1
    ? 'From SiliconDust\'s guide service. Tap a show to watch or record it.'
    : 'No guide data: SignalHop could not reach SiliconDust\'s guide service, or it has nothing for these channels.';
}

$('#guide-btn').addEventListener('click', openGuide);
$('#guide-done').addEventListener('click', () => guideDlg.close());
guideDlg.addEventListener('close', () => { guideFrom = 0; ahead = null; });
const remindNow = () => checkReminders((text, ch) => toast('remind', text, 'info', ['Watch', () => play(ch)]));
setTimeout(remindNow, 3000); // soon after the page opens, then every minute
setInterval(remindNow, 60000);
