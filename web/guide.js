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

async function openGuide() {
  guideDlg.showModal();
  await loadGuide(); // fresh data; the server caches it for 15 minutes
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
      b.className = 'g-prog' + (p.start <= now && p.end > now ? ' now' : '');
      b.style.left = pct(from);
      b.style.width = `calc(${pct(to - from)} - 2px)`;
      b.textContent = p.title;
      b.title = `${p.title} · ${clock(p.start)}–${clock(p.end)}`;
      b.addEventListener('click', () => { guideDlg.close(); play(c.GuideNumber); });
      line.append(b);
    }
    rows.push(guideRow(`${favs.has(c.GuideNumber) ? '★ ' : ''}${c.GuideNumber} ${c.GuideName}`, line));
  }
  $('#guide-grid').replaceChildren(...rows);
  $('#guide-note').textContent = rows.length > 1
    ? 'From SiliconDust\'s guide service. Tap a show to watch its channel.'
    : 'No guide data: SignalHop could not reach SiliconDust\'s guide service, or it has nothing for these channels.';
}

$('#guide-btn').addEventListener('click', openGuide);
$('#guide-done').addEventListener('click', () => guideDlg.close());
