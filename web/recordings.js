'use strict';
// Recordings: the Record button, the Recordings screen, and playing a recording.
let dvr = { enabled: false, jobs: [], rules: [], settings: {} };
let recTab = 'recorded';
const recDlg = $('#recordings');
const el = (tag, cls, text) => { const e = document.createElement(tag); if (cls) e.className = cls; if (text != null) e.textContent = text; return e; };
const btn = (text, fn) => { const b = el('button', 'icon-btn', text); b.type = 'button'; b.addEventListener('click', fn); return b; };
const gb = (n) => (n / 1e9 >= 1 ? (n / 1e9).toFixed(1) + ' GB' : Math.round(n / 1e6) + ' MB');
const when = (unix) => new Date(unix * 1000).toLocaleString([], { weekday: 'short', month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' });

async function loadDVR() {
  try { dvr = await api('/api/dvr'); } catch { return; }
  dvr.jobs = dvr.jobs || [];
  dvr.rules = dvr.rules || [];
  $('#rec-btn').hidden = !dvr.enabled;
  renderRecordButton();
  if (recDlg.open) renderRecordings();
}

function recordingNow(channel) { return dvr.jobs.find((j) => j.channel === channel && j.status === 'recording'); }

function renderRecordButton() {
  const b = $('#record-btn');
  b.hidden = !dvr.enabled || !current || !!tv.rec;
  const on = current && recordingNow(current);
  b.setAttribute('aria-pressed', on ? 'true' : 'false');
  b.lastChild.textContent = on ? 'Recording' : 'Record';
}

$('#record-btn').addEventListener('click', async () => {
  const on = recordingNow(current);
  try {
    if (on) {
      if (!confirm(`Stop recording ${on.title}? What was recorded is kept.`)) return;
      dvr = await postJSON(`/api/dvr/jobs/${on.id}/cancel`, {});
    } else {
      dvr = await postJSON('/api/dvr/record', { channel: current, start: 0 });
      toast('rec', 'Recording the show on now until it ends.', 'info', ['Recordings', openRecordings]);
    }
  } catch (e) { toast('rec', e.message); }
  setTimeout(loadDVR, 2000);
});

// warnRecording shows the notice the server sends a minute before a recording takes this viewer's tuner.
function warnRecording(status) {
  const mine = (status.tuners || []).find((t) => t.user === 'me');
  if (status.soon && mine && status.soon.stream === mine.stream) {
    toast('soon', `"${status.soon.title}" starts recording in a minute and needs this tuner. This stream will stop.`, 'warning', ['Recordings', openRecordings]);
  }
}

async function playRecording(rec, offset = 0) {
  offset = Math.max(0, Number(offset) || 0); // a recording never watched has no saved position
  const token = ++playToken;
  current = null;
  markCurrent();
  teardownPlayer();
  recDlg.close();
  showOverlay({ spinner: true, hint: 'Opening ' + rec.title + '…' });
  try {
    const res = await postJSON('/api/play', { session, recording: rec.id, offset, quality, audio: 0 });
    if (token !== playToken) { stop(res.session); return; }
    session = res.session;
    tracks = [];
    renderControls();
    startRewind(res, rec, offset);
    $('#playing-title').hidden = false;
    $('#playing-title').textContent = '▶ ' + rec.title + (rec.episodeNumber ? ' · ' + rec.episodeNumber : '');
    renderRecordButton();
    attach(res.playlist);
  } catch (e) {
    if (token === playToken) showOverlay({ message: e.message });
  }
}

function jobLine(j) {
  const parts = [`${j.channel}`, when(j.start)];
  if (j.status === 'recording') parts.push('recording now');
  else if (j.status === 'processing') parts.push(j.error ? 'converting (' + j.error + ')' : 'converting…');
  else if (j.length) parts.push(fmtTime(j.length));
  if (j.size) parts.push(gb(j.size));
  if (j.ads && j.ads.length) parts.push(`${j.ads.length} ad break${j.ads.length > 1 ? 's' : ''} found`);
  if (j.position > 30 && j.status === 'done') parts.push('watched to ' + fmtTime(j.position));
  return parts.join(' · ');
}

function item(j, actions) {
  const row = el('div', 'item');
  const text = el('div');
  const title = el('div', null, j.title + (j.episodeNumber ? ` · ${j.episodeNumber}` : '') + (j.episodeTitle ? ` · ${j.episodeTitle}` : ''));
  if (j.status === 'recording') title.prepend(el('span', 'rec-dot'));
  text.append(title, el('div', 'sub', jobLine(j)));
  if (j.status === 'failed' || j.conflict) text.append(el('div', 'warn', j.conflict ? 'No free tuner at this time: it starts when another recording ends.' : j.error));
  const acts = el('div', 'acts');
  acts.append(...actions);
  row.append(text, acts);
  return row;
}

function renderRecordings() {
  for (const b of recDlg.querySelectorAll('[role=tab]')) b.setAttribute('aria-selected', b.dataset.tab === recTab ? 'true' : 'false');
  $('#rec-rules').hidden = recTab !== 'rules';
  $('#rec-disk').textContent = `${gb(dvr.free)} free in the recordings folder · recordings use ${gb(dvr.used)}`;
  const list = $('#rec-list');
  const jobs = dvr.jobs;
  let rows = [];
  if (recTab === 'recorded') {
    const done = jobs.filter((j) => ['recording', 'processing', 'done', 'failed'].includes(j.status) && (j.status !== 'failed' || j.raw)).reverse();
    rows = done.map((j) => item(j, [
      ...(j.status === 'failed' ? [btn('Try again', async () => { dvr = await postJSON(`/api/dvr/jobs/${j.id}/retry`, {}); renderRecordings(); })] : []),
      ...(j.status !== 'failed' ? [btn(j.position > 30 && j.status === 'done' ? 'Resume' : 'Watch', () => playRecording(j, j.status === 'done' ? Math.max(0, j.position - 5) : 0))] : []),
      j.status === 'recording'
        ? btn('Stop', async () => { dvr = await postJSON(`/api/dvr/jobs/${j.id}/cancel`, {}); renderRecordings(); })
        : btn('Delete', async () => {
          if (!confirm(`Delete ${j.title}${j.episodeNumber ? ' ' + j.episodeNumber : ''}? The file is removed from the recordings folder.`)) return;
          try { dvr = await api(`/api/dvr/jobs/${j.id}`, { method: 'DELETE' }); } catch (e) { msg(e.message); }
          renderRecordings();
        }),
    ]));
    if (!rows.length) rows = [el('p', 'hint', 'Nothing recorded yet. Use Record while watching, or tap a show in the Guide.')];
  } else if (recTab === 'upcoming') {
    rows = jobs.filter((j) => j.status === 'scheduled').map((j) => item(j, [btn('Cancel', async () => {
      dvr = await postJSON(`/api/dvr/jobs/${j.id}/cancel`, {});
      renderRecordings();
    })]));
    if (!rows.length) rows = [el('p', 'hint', 'Nothing planned. Shows to record appear here up to about two days ahead.')];
  } else {
    rows = dvr.rules.map((r) => item({ title: r.title, start: r.start || 0 }, [btn('Delete', async () => {
      if (!confirm(`Delete the rule for ${r.title}? Recordings already made stay.`)) return;
      dvr = await api(`/api/dvr/rules/${r.id}`, { method: 'DELETE' });
      renderRecordings();
    })]));
    rows.forEach((row, i) => { row.querySelector('.sub').textContent = ruleLine(dvr.rules[i]); });
    const s = dvr.settings;
    $('#ds-format').value = s.format;
    $('#ds-cut').checked = s.cutAds;
    $('#ds-keep').checked = s.keepOriginal;
    $('#ds-before').value = s.padBefore;
    $('#ds-after').value = s.padAfter;
    $('#tf-channel').replaceChildren(...channels.map((c) => new Option(`${c.GuideNumber} ${c.GuideName}`, c.GuideNumber)));
  }
  list.replaceChildren(...rows);
}

function ruleLine(r) {
  if (r.kind === 'series') return `Series · ${r.newOnly ? 'new episodes' : 'all episodes'} · ${r.channel || 'any channel'}`;
  const t = new Date(r.start * 1000).toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' });
  return `${r.channel} · ${{ once: when(r.start), daily: 'every day ' + t, weekdays: 'weekdays ' + t, weekly: 'weekly from ' + when(r.start) }[r.repeat]} · ${r.minutes} min`;
}

function msg(text) { $('#rec-msg').hidden = !text; $('#rec-msg').textContent = text; }

function openRecordings() {
  msg('');
  recDlg.showModal();
  loadDVR();
}

for (const b of recDlg.querySelectorAll('[role=tab]')) b.addEventListener('click', () => { recTab = b.dataset.tab; renderRecordings(); });
$('#rec-btn').addEventListener('click', openRecordings);
$('#rec-done').addEventListener('click', () => recDlg.close());
$('#time-form').addEventListener('submit', async (e) => {
  e.preventDefault();
  try {
    dvr = await postJSON('/api/dvr/rules', {
      kind: 'time', channel: $('#tf-channel').value, title: $('#tf-name').value || 'Recording',
      start: Math.floor(new Date($('#tf-start').value).getTime() / 1000), minutes: Number($('#tf-minutes').value), repeat: $('#tf-repeat').value,
    });
    msg('Added.');
    renderRecordings();
  } catch (err) { msg(err.message); }
});
$('#dvr-settings').addEventListener('change', async () => {
  try {
    dvr = await postJSON('/api/dvr/settings', {
      format: $('#ds-format').value, cutAds: $('#ds-cut').checked, keepOriginal: $('#ds-keep').checked,
      padBefore: Number($('#ds-before').value), padAfter: Number($('#ds-after').value),
    });
    msg('Saved.');
  } catch (err) { msg(err.message); }
});

loadDVR();
setInterval(loadDVR, 30000);
