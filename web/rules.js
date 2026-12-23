'use strict';
// Editing a recording rule in place, in Recordings → Rules.

function field(label, input) { const l = el('label', null, label); l.append(input); return l; }
function select(options, value) {
  const s = document.createElement('select');
  s.append(...options.map(([v, t]) => new Option(t, v)));
  s.value = String(value);
  return s;
}
function number(value, min, max, placeholder) {
  const i = document.createElement('input');
  Object.assign(i, { type: 'number', min, max, placeholder: placeholder || '' });
  if (value != null) i.value = value;
  return i;
}
// localInput formats unix seconds for a datetime-local field, in this browser's time zone.
function localInput(unix) {
  const d = new Date(unix * 1000);
  return new Date(d.getTime() - d.getTimezoneOffset() * 60000).toISOString().slice(0, 16);
}

function editRule(r, row) {
  const form = el('form', 'time-form rule-edit');
  const chans = channels.map((c) => [c.GuideNumber, `${c.GuideNumber} ${c.GuideName}`]);
  const before = number(r.before, 0, 60, 'default');
  const after = number(r.after, 0, 60, 'default');
  const pads = [field('Start early (minutes)', before), field('End late (minutes)', after)];
  const padValue = (i) => (i.value === '' ? null : Number(i.value)); // blank: use the setting
  let read;
  const prio = select([[0, 'Normal'], [1, 'High'], [2, 'Highest']], r.priority || 0);
  pads.push(field('When tuners run out', prio));
  if (r.kind === 'keyword') {
    form.append(el('b', null, `Edit: "${r.title}"`), ...pads);
    read = () => ({});
  } else if (r.kind === 'series') {
    const eps = select([['true', 'New episodes only'], ['false', 'Every episode, once']], !!r.newOnly);
    const ch = select([['', 'Any channel'], ...chans], r.channel || '');
    const keep = select([[0, 'All episodes'], [3, 'Newest 3 episodes'], [5, 'Newest 5 episodes'], [10, 'Newest 10 episodes']], r.keep || 0);
    if (keep.value === '') { keep.append(new Option(`Newest ${r.keep} episodes`, r.keep)); keep.value = String(r.keep); }
    form.append(el('b', null, 'Edit series: ' + r.title), field('Episodes', eps), field('Channel', ch), field('Keep', keep), ...pads);
    read = () => ({ newOnly: eps.value === 'true', channel: ch.value, keep: Number(keep.value) });
  } else {
    const ch = select(chans, r.channel);
    const start = document.createElement('input');
    Object.assign(start, { type: 'datetime-local', required: true, value: localInput(r.start) });
    const mins = number(r.minutes, 1, 720);
    const rep = select([['once', 'Once'], ['daily', 'Every day'], ['weekdays', 'Weekdays'], ['weekly', 'Every week']], r.repeat);
    const name = document.createElement('input');
    Object.assign(name, { maxLength: 60, value: r.title });
    const nameField = field('Name', name);
    nameField.className = 'span';
    form.append(el('b', null, 'Edit time rule: ' + r.title), field('Channel', ch), field('Start', start), field('Length (minutes)', mins), field('Repeat', rep), nameField, ...pads);
    read = () => ({ channel: ch.value, start: Math.floor(new Date(start.value).getTime() / 1000), minutes: Number(mins.value), repeat: rep.value, title: name.value || 'Recording' });
  }
  const acts = el('div', 'acts span');
  const save = el('button', 'icon-btn main-btn', 'Save');
  save.type = 'submit';
  acts.append(btn('Cancel', () => renderRecordings()), save);
  form.append(acts);
  form.addEventListener('submit', async (e) => {
    e.preventDefault();
    try {
      dvr = await api(`/api/dvr/rules/${r.id}`, { method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ ...read(), priority: Number(prio.value), before: padValue(before), after: padValue(after) }) });
      toast('rec', 'Saved. Upcoming recordings were planned again.', 'info');
      renderRecordings();
    } catch (err) { toast('rec', err.message); }
  });
  row.replaceWith(form);
  form.querySelector('select, input').focus();
}

// Keyword and team rules (dvr_keyword.go).
$('#kw-form').addEventListener('submit', async (e) => {
  e.preventDefault();
  try {
    dvr = await postJSON('/api/dvr/rules', { kind: 'keyword', title: $('#kw-words').value, sportsOnly: $('#kw-sports').value === 'true', priority: Number($('#kw-prio').value) });
    toast('rec', `Shows with "${$('#kw-words').value}" in the next two days will be recorded, and new ones as the guide adds them.`, 'info');
    $('#kw-words').value = '';
    renderRecordings();
  } catch (err) { toast('rec', err.message); }
});
