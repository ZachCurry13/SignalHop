'use strict';
// Tuner panel: shows the HDHomeRun in use, lets the viewer search again or pick another.
const dialog = $('#tuner-dialog');

function tunerLabel(t) {
  return `${t.name || 'HDHomeRun'} ${t.model ? '(' + t.model + ') ' : ''}at ${t.host}`;
}

function tunerMessage(text) {
  const m = $('#tuner-msg');
  m.hidden = !text;
  m.textContent = text;
}

function renderTuner(s) {
  const cur = s.current;
  $('#tuner-btn').textContent = cur ? 'Tuner: ' + (cur.name || cur.host) : 'Tuner: none';
  $('#tuner-current').textContent = cur ? 'In use: ' + tunerLabel(cur) : 'No tuner found yet.';
  $('#tuner-note').textContent = s.fixed
    ? 'Set by the HDHR_IP setting, so it cannot be changed here.'
    : s.saves ? 'A tuner picked here is remembered.' : 'A tuner picked here is forgotten when the app restarts (no /config folder).';
  for (const el of [$('#tuner-search'), $('#tuner-manual')]) el.hidden = s.fixed;

  const others = (s.found || []).filter((t) => !cur || t.deviceId !== cur.deviceId);
  $('#tuner-found').replaceChildren(...(s.fixed ? [] : others).map((t) => {
    const b = document.createElement('button');
    b.type = 'button';
    b.className = 'channel';
    b.textContent = 'Use ' + tunerLabel(t);
    b.addEventListener('click', () => chooseTuner(t.host));
    return b;
  }));
}

async function refreshTuner(search) {
  if (search) {
    $('#tuner-search').disabled = true;
    tunerMessage('Searching…');
  }
  try {
    const s = await api(search ? '/api/tuner/search' : '/api/tuner', search ? { method: 'POST' } : undefined);
    renderTuner(s);
    tunerMessage(search && !s.current ? 'No HDHomeRun found. Check it is on and on the same network, or enter its address.' : '');
    return s;
  } catch (e) {
    tunerMessage(e.message);
  } finally {
    $('#tuner-search').disabled = false;
  }
}

async function chooseTuner(host) {
  tunerMessage('Connecting…');
  try {
    renderTuner(await postJSON('/api/tuner', { host }));
    tunerMessage('');
    dialog.close();
    // The server stopped streams on the old tuner; start fresh on the new one.
    teardownPlayer();
    current = null;
    showOverlay({ hint: 'Pick a channel to start watching.' });
    loadChannels(false);
    pollTuners();
  } catch (e) {
    tunerMessage(e.message);
  }
}

// openTuner shows the panel; with no tuner yet it searches right away.
async function openTuner() {
  if (!dialog.open) dialog.showModal();
  loadEncoder();
  const s = await refreshTuner(false);
  if (s && !s.current && !s.fixed) {
    const found = await refreshTuner(true);
    if (found && found.current) { // only on success, or a failed load would reopen this
      dialog.close();
      loadChannels(false);
    }
  }
}

async function loadEncoder() {
  try {
    const e = await api('/api/encoder');
    $('#hw-row').hidden = !e.available;
    $('#hw-on').checked = e.on;
    $('#hw-note').textContent = 'Hardware encoding: ' + e.note + (e.available ? ' Applies to the next channel you start.' : '');
  } catch { /* older server */ }
}

$('#hw-on').addEventListener('change', async (e) => {
  try {
    await postJSON('/api/encoder', { on: e.target.checked });
  } catch (err) {
    tunerMessage(err.message);
  }
  loadEncoder();
});
$('#show-hidden').addEventListener('change', (e) => { showHidden = e.target.checked; renderChannels(); });
$('#refresh').addEventListener('click', () => loadChannels(true));
$('#tuner-btn').addEventListener('click', openTuner);
$('#tuner-search').addEventListener('click', () => refreshTuner(true));
$('#tuner-manual').addEventListener('submit', (e) => {
  e.preventDefault();
  const host = $('#tuner-host').value.trim();
  if (host) chooseTuner(host);
});
refreshTuner(false);
