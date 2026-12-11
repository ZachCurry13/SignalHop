'use strict';
// Tuner panel: shows the HDHomeRun in use, lets the viewer search again or pick another.
const dialog = $('#settings'); // the tuner is a Settings page (parts/settings.html)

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

// renderUsage shows what each tuner is doing; another viewer's stream can be stopped.
function renderUsage(status) {
  if (!dialog.open) return;
  $('#usage').replaceChildren(...(status.tuners || []).map((t, i) => {
    const row = document.createElement('div');
    row.className = 'tun';
    const text = document.createElement('div');
    const what = document.createElement('div');
    what.textContent = `Tuner ${i + 1} · ` + (t.user ? `${t.channel || '…'} ${t.name || ''}` : 'free');
    const who = document.createElement('div');
    who.className = 'who';
    const mins = t.since ? ` · ${Math.max(1, Math.round((Date.now() / 1000 - t.since) / 60))} min` : '';
    const shared = (t.shared > 1 ? ` · shared by ${t.shared}` : '') + (t.devices ? ` · on ${t.devices}` : '');
    who.textContent = {
      me: 'SignalHop, this browser' + shared,
      signalhop: 'SignalHop, another viewer' + mins + shared,
      plex: 'Plex or another app (through SignalHop)' + mins + shared,
      recording: 'Recording' + shared,
      other: 'Another device (a TV, the HDHomeRun app, another recorder)',
    }[t.user] || '';
    text.append(what, who);
    row.append(text);
    const act = (label, ask, fn) => {
      const b = document.createElement('button');
      b.type = 'button';
      b.className = 'icon-btn';
      b.textContent = label;
      b.addEventListener('click', async () => {
        if (ask && !confirm(ask)) return;
        try { await fn(); } catch (e) { tunerMessage(e.message); }
        pollTuners();
      });
      row.append(b);
    };
    const n = i + 1;
    if (['signalhop', 'plex'].includes(t.user) && t.stream) {
      act('Stop', t.shared > 1 ? `Stop tuner ${n}? All ${t.shared} streams of ${t.channel} on it stop.` : '', () => postJSON('/api/tuner/stop', { stream: t.stream }));
    } else if (t.user === 'other') {
      act('Free tuner', `Free tuner ${n}? Whatever is watching ${t.channel || 'it'} on another device (a TV, app or recorder) stops.`,
        () => postJSON('/api/tuner/free', { tuner: t.resource }));
    } else if (t.user === 'recording' && typeof openRecordings === 'function') {
      act('Recordings', '', async () => { dialog.close(); openRecordings(); });
    }
    return row;
  }));
}

// The running version: beside the name, and in this panel (phones hide the name).
api('/api/version').then(({ version, newer }) => {
  const v = /^[0-9]/.test(version) ? 'v' + version : version;
  $('#version').textContent = v + (newer ? ` · v${newer} is out` : '');
  $('#about').textContent = 'SignalHop ' + v + (newer
    ? `. Version ${newer} is out: in TrueNAS, edit the app and change the image tag to ${newer} (or pull it with Docker). The release page says what changed.` : '');
}).catch(() => {});

// After an update, a page left open still runs the old version: say so once, with Reload.
let pageVersion = null, updateSaid = false;
function checkVersion(v) {
  if (!v) return;
  if (pageVersion === null) { pageVersion = v; return; }
  if (v === pageVersion || updateSaid) return;
  updateSaid = true;
  toast('update', `SignalHop was updated to ${/^[0-9]/.test(v) ? 'v' + v : v}. Reload this page to use it.`, 'info', ['Reload', () => location.reload()]);
}

// Theme: follow the device, or pin dark or light in this browser.
function applyTheme(v) {
  $('#light-theme').media = v === 'light' ? 'all' : v === 'dark' ? 'not all' : '(prefers-color-scheme: light)';
  $('#theme').value = v;
}
$('#theme').addEventListener('change', (e) => {
  localStorage.setItem('signalhop.theme', e.target.value);
  applyTheme(e.target.value);
});
applyTheme(['dark', 'light'].includes(localStorage.getItem('signalhop.theme')) ? localStorage.getItem('signalhop.theme') : 'auto');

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

// The Tuner page; with no tuner yet it searches right away.
const openTuner = () => openSettings('tuner');
onPage('playback', () => loadEncoder());
onPage('tuner', async () => {
  pollTuners();
  const s = await refreshTuner(false);
  if (s && !s.current && !s.fixed) {
    const found = await refreshTuner(true);
    if (found && found.current) { // only on success, or a failed load would reopen this
      dialog.close();
      loadChannels(false);
    }
  }
});

async function loadEncoder() {
  try {
    const e = await api('/api/encoder');
    $('#hw-row').hidden = !e.available;
    $('#hw-on').checked = e.on;
    $('#hw-note').textContent = 'Hardware encoding: ' + e.note + (e.available ? ' Applies to the next channel started.' : '') +
      (e.saves === false ? ' ⚠ Settings in this panel are forgotten when SignalHop restarts: it has no writable /config folder.' : '');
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
$('#refresh').addEventListener('click', () => loadChannels(true));
$('#tuner-btn').addEventListener('click', openTuner);
$('#tuner-search').addEventListener('click', () => refreshTuner(true));
$('#tuner-manual').addEventListener('submit', (e) => {
  e.preventDefault();
  const host = $('#tuner-host').value.trim();
  if (host) chooseTuner(host);
});
refreshTuner(false);
