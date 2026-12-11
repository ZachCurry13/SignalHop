'use strict';
// Back up and restore settings as one file. Restoring goes through the same checks as
// changing each setting in the page; a rule that no longer fits (a series gone from the
// guide) is skipped and counted.
$('#backup-save').addEventListener('click', async () => {
  try {
    const [disp, people, d] = await Promise.all([api('/api/display'), api('/api/profiles'), api('/api/dvr')]);
    const file = {
      signalhop: 1, made: new Date().toISOString(), display: disp, profiles: people,
      favs: [...JSON.parse(localStorage.getItem('signalhop.favs') || '[]')], hidden: JSON.parse(localStorage.getItem('signalhop.hidden') || '[]'),
      rules: d.rules || [], recording: d.settings || null,
    };
    const a = el('a');
    a.href = URL.createObjectURL(new Blob([JSON.stringify(file, null, 1)], { type: 'application/json' }));
    a.download = `signalhop-backup-${new Date().toISOString().slice(0, 10)}.json`;
    a.click();
    setTimeout(() => URL.revokeObjectURL(a.href), 1000);
  } catch (e) { $('#backup-note').textContent = e.message; }
});

$('#backup-load').addEventListener('change', async (e) => {
  const f = e.target.files[0];
  e.target.value = '';
  if (!f) return;
  let b;
  try { b = JSON.parse(await f.text()); } catch { $('#backup-note').textContent = 'That file is not a SignalHop backup.'; return; }
  if (!b || b.signalhop !== 1) { $('#backup-note').textContent = 'That file is not a SignalHop backup.'; return; }
  if (!confirm('Restore this backup? Display choices, people and recording settings are replaced; its recording rules are added to the ones here.')) return;
  let skipped = 0;
  const step = (p) => p.catch(() => { skipped++; });
  if (b.display) await step(postJSON('/api/display', b.display));
  for (const [name, p] of Object.entries(b.profiles || {})) await step(postJSON('/api/profiles', { name, favs: p.favs || [], hidden: p.hidden || [] }));
  if (b.recording && dvr.enabled) await step(postJSON('/api/dvr/settings', b.recording));
  const have = new Set((dvr.rules || []).map((r) => [r.kind, r.seriesId, r.title, r.channel, r.start].join('|')));
  for (const r of b.rules || []) {
    if (!dvr.enabled || have.has([r.kind, r.seriesId, r.title, r.channel, r.start].join('|'))) continue;
    const { id, ...rule } = r;
    await step(postJSON('/api/dvr/rules', rule));
  }
  if (Array.isArray(b.favs)) localStorage.setItem('signalhop.favs', JSON.stringify(b.favs.filter((x) => typeof x === 'string')));
  if (Array.isArray(b.hidden)) localStorage.setItem('signalhop.hidden', JSON.stringify(b.hidden.filter((x) => typeof x === 'string')));
  $('#backup-note').textContent = 'Restored' + (skipped ? `; ${skipped} part${skipped > 1 ? 's' : ''} did not fit and were skipped` : '') + '. Reloading…';
  setTimeout(() => location.reload(), 2500);
});
