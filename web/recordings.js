'use strict';
// Recordings: the Record button and the Recordings screen. Playing one is in play-rec.js.
let dvr = { enabled: false, jobs: [], rules: [], settings: {} };
let recTab = 'recorded';
const recDlg = $('#recordings');
const el = (tag, cls, text) => { const e = document.createElement(tag); if (cls) e.className = cls; if (text != null) e.textContent = text; return e; };
const btn = (text, fn) => { const b = el('button', 'icon-btn', text); b.type = 'button'; b.addEventListener('click', fn); return b; };
const gb = (n) => (n / 1e9 >= 1 ? (n / 1e9).toFixed(1) + ' GB' : Math.ceil(n / 1e6) + ' MB');
const when = (unix) => new Date(unix * 1000).toLocaleString([], { weekday: 'short', month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' });

async function loadDVR() {
  try { dvr = await api('/api/dvr'); } catch { return; }
  $('#rec-btn').hidden = !dvr.enabled;
  renderRecordButton();
  if (recDlg.open && !$('#rec-list').querySelector('form, select:focus')) renderRecordings(); // not while a rule is being edited
}

// The show on now being recorded; not the one before it, which may still run a few minutes late.
function recordingNow(channel) { return dvr.jobs.find((j) => j.channel === channel && j.status === 'recording' && j.end > Date.now() / 1000); }
// planFor is the planned or running recording of a show in the guide, if there is one.
function planFor(channel, start) { return dvr.jobs.find((j) => j.channel === channel && j.start === start && ['scheduled', 'recording'].includes(j.status)); }
// unplan cancels a planned recording, or stops a running one after asking.
async function unplan(j) {
  if (j.status === 'recording' && !confirm(`Stop recording ${j.title}? What was recorded is kept.`)) return;
  dvr = await postJSON(`/api/dvr/jobs/${j.id}/cancel`, {});
}

function renderRecordButton() {
  const b = $('#record-btn');
  b.hidden = !dvr.enabled || !current || !!tv.rec;
  const on = current && recordingNow(current);
  b.setAttribute('aria-pressed', on ? 'true' : 'false');
  b.lastChild.textContent = on ? 'Recording' : 'Record';
}

const recMenu = $('#rec-menu');
async function startRecord(extra = {}) {
  recMenu.hidden = true;
  try {
    dvr = await postJSON('/api/dvr/record', { channel: current, start: 0, ...extra });
    toast('rec', extra.earlier ? 'Recording from now. The earlier part is saved as its own clip.' : 'Recording the show on now until it ends.', 'info', ['Recordings', openRecordings]);
  } catch (e) { toast('rec', e.message); }
  setTimeout(loadDVR, 2000);
}

$('#record-btn').addEventListener('click', async () => {
  const on = recordingNow(current);
  if (!on) {
    // What was watched is still in the rewind buffer, so offer to keep it too.
    const have = tv.playlist && !tv.rec ? Math.floor(available()) : 0;
    if (have < 60) return startRecord();
    const item = (text, extra) => { const b = el('button', null, text); b.type = 'button'; b.setAttribute('role', 'menuitem'); b.addEventListener('click', () => startRecord(extra)); return b; };
    const id = tv.playlist.split('/')[2];
    recMenu.replaceChildren(item('From now', {}),
      item('Include the show so far', { session: id, earlier: -1 }),
      item(`Include the last ${fmtTime(Math.min(have, 300))}`, { session: id, earlier: Math.min(have, 300) }));
    recMenu.hidden = !recMenu.hidden;
    return;
  }
  try { await unplan(on); } catch (e) { toast('rec', e.message); }
  setTimeout(loadDVR, 2000);
});
document.addEventListener('click', (e) => { if (!e.target.closest('#record-btn, #rec-menu')) recMenu.hidden = true; });

// warnRecording shows the notice the server sends a minute before a recording takes this viewer's tuner.
function warnRecording(status) {
  if (status.soon && current && !tv.rec && status.soon.channel === current) {
    toast('soon', `"${status.soon.title}" starts recording in a minute and needs this tuner. This stream will stop.`, 'warning', ['Recordings', openRecordings]);
  }
}

function jobLine(j) {
  const parts = [`${j.channel}`, when(j.start)];
  if ((j.file || '').startsWith('Clips/')) parts.unshift('✂ Clip');
  if (j.status === 'recording') parts.push('recording now');
  else if (j.status === 'processing') parts.push(j.error ? 'converting (' + j.error + ')' : 'converting…');
  else if (j.length) parts.push(fmtTime(j.length));
  if (j.size) parts.push(gb(j.size));
  if (j.ads && j.ads.length) parts.push(`${j.ads.length} ad break${j.ads.length > 1 ? 's' : ''} found`);
  if (dvr.cc && dvr.cc[j.id]) parts.push('captions');
  else if (j.captions && j.captions !== 'made') parts.push({ waiting: 'captions waiting', making: 'making captions…', failed: 'captions failed' }[j.captions] || '');
  if (pos(j) > 30 && j.status === 'done') parts.push('watched to ' + fmtTime(pos(j)));
  return parts.join(' · ');
}

function item(j, actions) {
  const row = el('div', 'item');
  const text = el('div');
  const title = el('div', null, j.title + (j.episodeNumber ? ` · ${j.episodeNumber}` : '') + (j.episodeTitle ? ` · ${j.episodeTitle}` : ''));
  if (j.status === 'recording') title.prepend(el('span', 'rec-dot'));
  text.append(title, el('div', 'sub', jobLine(j)));
  const why = j.conflict ? 'No free tuner at this time: it starts when another recording ends.'
    : ['failed', 'missed', 'recording', 'done'].includes(j.status) ? j.error : '';
  if (why) text.append(el('div', 'warn', why));
  const acts = el('div', 'acts');
  acts.append(...actions);
  row.append(text, acts);
  return row;
}

// act runs a button's request, then shows the list as it is now, or says what went wrong.
const act = (fn) => async () => {
  untoast('rec');
  try { await fn(); } catch (e) { toast('rec', e.message); }
  renderRecordings();
};
const removeJob = (j, ask) => act(async () => { if (confirm(ask)) dvr = await api(`/api/dvr/jobs/${j.id}`, { method: 'DELETE' }); });

function renderRecordings() {
  for (const b of recDlg.querySelectorAll('[role=tab]')) b.setAttribute('aria-selected', b.dataset.tab === recTab ? 'true' : 'false');
  $('#rec-rules').hidden = recTab !== 'rules';
  $('#said-q').hidden = recTab !== 'recorded';
  if (recTab === 'recorded' && $('#said-q').value.trim().length >= 3) return; // search results are showing (said.js)
  $('#rec-disk').textContent = `${gb(dvr.free)} free in the recordings folder · recordings use ${gb(dvr.used)}`;
  const list = $('#rec-list');
  const jobs = dvr.jobs;
  let rows = [];
  if (recTab === 'recorded') {
    const done = jobs.filter((j) => ['recording', 'processing', 'done', 'failed'].includes(j.status) && (j.status !== 'failed' || j.raw)).reverse();
    rows = groupRecordings(done, (j) => item(j, [
      ...(j.status === 'failed' ? [btn('Try again', act(async () => { dvr = await postJSON(`/api/dvr/jobs/${j.id}/retry`, {}); }))] : []),
      ...(j.status !== 'failed' ? [btn(pos(j) > 30 && j.status === 'done' ? 'Resume' : 'Watch', () => playRecording(j, j.status === 'done' ? Math.max(0, pos(j) - 5) : 0))] : []),
      ...(j.status === 'done' && !(dvr.cc && dvr.cc[j.id]) && aiState.captions && !['waiting', 'making'].includes(j.captions)
        ? [btn('Make captions', act(async () => { dvr = await postJSON(`/api/dvr/jobs/${j.id}/captions`, {}); }))] : []),
      j.status === 'recording' ? btn('Stop', act(() => unplan(j)))
        : btn('Delete', removeJob(j, `Delete ${j.title}${j.episodeNumber ? ' ' + j.episodeNumber : ''}? The file is removed from the recordings folder.`)),
      ...(j.status === 'done' ? [downloadMenu(j)] : []),
    ]));
    if (!rows.length) rows = [el('p', 'hint', 'Nothing recorded yet. Use Record while watching, or tap a show in the Guide.')];
    const none = jobs.filter((j) => j.status === 'missed' || (j.status === 'failed' && !j.raw)).reverse(); // forgotten after a week
    if (none.length) rows.unshift(el('p', 'group', 'Not recorded'), ...none.map((j) => item(j, [btn('Remove', removeJob(j, `Remove ${j.title} from this list?`))])), el('p', 'group', 'Recorded'));
    const cleaned = jobs.filter((j) => j.status === 'cleaned').reverse();
    if (cleaned.length) rows.push(el('p', 'group', 'Cleaned up'), ...cleaned.map((j) => { const r = item(j, []); r.querySelector('.sub').textContent = `${j.channel} · ${when(j.start)} · ${j.error}`; return r; }));
  } else if (recTab === 'upcoming') {
    rows = jobs.filter((j) => j.status === 'scheduled').map((j) => item(j, [btn('Cancel', act(() => unplan(j)))]));
    if (!rows.length) rows = [el('p', 'hint', 'Nothing planned. Shows to record appear here up to about two days ahead.')];
  } else {
    rows = dvr.rules.map((r) => item({ title: r.title, start: r.start || 0 }, [btn('Edit', (e) => editRule(r, e.target.closest('.item'))), btn('Delete', act(async () => {
      if (confirm(`Delete the rule for ${r.title}? Recordings already made stay.`)) dvr = await api(`/api/dvr/rules/${r.id}`, { method: 'DELETE' });
    }))]));
    rows.forEach((row, i) => { row.querySelector('.sub').textContent = ruleLine(dvr.rules[i]); });
    fillSettings(dvr.settings);
    $('#tf-channel').replaceChildren(...channels.map((c) => new Option(`${c.GuideNumber} ${c.GuideName}`, c.GuideNumber)));
  }
  const open = [...list.querySelectorAll('details[open]')].map((d) => d.dataset.key);
  list.replaceChildren(...rows);
  for (const d of list.querySelectorAll('details')) d.open = open.includes(d.dataset.key); // this runs every 30 seconds
}

function ruleLine(r) {
  const p = ['', ' · high priority', ' · highest priority'][r.priority || 0];
  if (r.kind === 'keyword') return `${r.sportsOnly ? 'Team · sports with' : 'Words ·'} "${r.title}" · any channel` + p;
  return ruleLineBase(r) + p;
}

function ruleLineBase(r) {
  if (r.kind === 'series') return `Series · ${r.newOnly ? 'new episodes' : 'all episodes'} · ${r.channel || 'any channel'}${r.keep ? ' · keeps newest ' + r.keep : ''}`;
  const t = new Date(r.start * 1000).toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' });
  return `${r.channel} · ${{ once: when(r.start), daily: 'every day ' + t, weekdays: 'weekdays ' + t, weekly: 'weekly from ' + when(r.start) }[r.repeat]} · ${r.minutes} min`;
}

function openRecordings() {
  api('/api/ai').then((v) => { aiState = v; renderRecordings(); }).catch(() => {}); // for Make captions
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
    toast('rec', 'Added.', 'info');
    renderRecordings();
  } catch (err) { toast('rec', err.message); }
});

loadDVR();
setInterval(loadDVR, 30000);
