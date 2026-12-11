'use strict';
// Recordings → Search what was said: caption lines (broadcast or AI) of saved
// recordings; a line opens its recording 5 seconds before it.

let saidTimer = 0;
$('#said-q').addEventListener('input', () => {
  clearTimeout(saidTimer);
  saidTimer = setTimeout(searchSaid, 400);
});

async function searchSaid() {
  const q = $('#said-q').value.trim();
  if (q.length < 3) { renderRecordings(); return; }
  try {
    const r = await api('/api/dvr/said?q=' + encodeURIComponent(q));
    if ($('#said-q').value.trim() !== q) return; // typed on meanwhile
    const rows = r.hits.map((h) => {
      const row = el('button', 'item said-hit');
      row.type = 'button';
      row.append(el('div', null, `${h.title} · ${fmtTime(h.at)}`), el('div', 'sub', `“${h.text}”`));
      row.addEventListener('click', () => {
        const j = dvr.jobs.find((x) => x.id === h.id);
        if (j) { recDlg.close(); playRecording(j, Math.max(0, h.at - 5)); }
      });
      return row;
    });
    $('#rec-list').replaceChildren(...(rows.length ? rows
      : [el('p', 'hint', 'Not found in any recording\'s captions. Recordings without captions cannot be searched: Make captions adds them.')]));
  } catch (e) { $('#rec-list').replaceChildren(el('p', 'hint', e.message)); }
}
