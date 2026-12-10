'use strict';
// Guide view: the next three hours on every channel; tapping a show plays its channel.
const guideDlg = $('#guide');
const span = 3 * 3600; // seconds shown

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
    el('span', 'hint', `${c.GuideNumber} ${c.GuideName} · ${clock(p.start)}–${clock(p.end)}`));
  const items = [item(p.start <= now ? '▶ Watch now' : '▶ Watch this channel', () => { guideDlg.close(); play(c.GuideNumber); })];
  const rec = async (path, body, note) => {
    dvr = await postJSON(path, body);
    toast('rec', note, 'info', ['Recordings', () => { guideDlg.close(); openRecordings(); }]);
    openGuide();
  };
  if (dvr.enabled) {
    items.push(item('● Record this show', () => rec('/api/dvr/record', { channel: c.GuideNumber, start: p.start }, `${p.title} will be recorded.`)));
    if (p.seriesId) {
      items.push(item('● Record series: new episodes', () => rec('/api/dvr/rules', { kind: 'series', seriesId: p.seriesId, newOnly: true }, `New episodes of ${p.title} will be recorded.`)));
      items.push(item('● Record series: all episodes', () => rec('/api/dvr/rules', { kind: 'series', seriesId: p.seriesId }, `All episodes of ${p.title} will be recorded, each once.`)));
    }
  }
  items.push(item('Close', () => {}));
  menu.replaceChildren(head, ...items);
  guideDlg.append(menu); // inside the dialog, so it shows above it
  const box = anchor.getBoundingClientRect();
  const host = guideDlg.getBoundingClientRect();
  menu.style.left = Math.min(box.left - host.left, host.width - 300) + 'px';
  menu.style.top = box.bottom - host.top + 4 + 'px';
  menu.hidden = false;
  menu.querySelector('button').focus();
}

async function openGuide() {
  if (!guideDlg.open) guideDlg.showModal();
  $('#show-menu').hidden = true;
  await Promise.all([loadGuide(), loadDVR()]); // fresh data; the server caches the guide for 15 minutes
  const now = Date.now() / 1000;
  const start = Math.floor(now / 1800) * 1800; // on the half hour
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
    const progs = (guideData[c.GuideNumber] || []).filter((p) => p.end > start && p.start < start + span);
    if (!progs.length) continue;
    const line = document.createElement('div');
    line.className = 'g-line';
    for (const p of progs) {
      const from = Math.max(p.start, start) - start;
      const to = Math.min(p.end, start + span) - start;
      const b = document.createElement('button');
      b.type = 'button';
      const planned = dvr.jobs.some((j) => j.channel === c.GuideNumber && j.start === p.start && ['scheduled', 'recording'].includes(j.status));
      b.className = 'g-prog' + (p.start <= now && p.end > now ? ' now' : '') + (planned ? ' rec' : '');
      b.style.left = pct(from);
      b.style.width = `calc(${pct(to - from)} - 2px)`;
      b.textContent = p.title;
      if (planned) b.prepend(el('span', 'rec-dot'));
      b.title = `${p.title} · ${clock(p.start)}–${clock(p.end)}`;
      b.addEventListener('click', (e) => showMenu(c, p, e.currentTarget));
      line.append(b);
    }
    rows.push(guideRow(`${favs.has(c.GuideNumber) ? '★ ' : ''}${c.GuideNumber} ${c.GuideName}`, line));
  }
  $('#guide-grid').replaceChildren(...rows);
  $('#guide-note').textContent = rows.length > 1
    ? 'From SiliconDust\'s guide service. Tap a show to watch or record it.'
    : 'No guide data: SignalHop could not reach SiliconDust\'s guide service, or it has nothing for these channels.';
}

$('#guide-btn').addEventListener('click', openGuide);
$('#guide-done').addEventListener('click', () => guideDlg.close());
