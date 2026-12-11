'use strict';
// Settings pages Recording, Cleanup, Alerts, and Plex/Jellyfin/Emby. Each saves on change.

function fillSettings(s) {
  if (document.activeElement && document.activeElement.closest('.ds-form')) return; // don't fight typing
  $('#ds-format').value = s.format;
  $('#ds-cut').checked = s.cutAds;
  $('#ds-keep').checked = s.keepOriginal;
  $('#ds-before').value = s.padBefore;
  $('#ds-after').value = s.padAfter;
  $('#ds-low').value = s.lowSpaceGB;
  $('#ds-clean-low').checked = s.cleanLow;
  $('#ds-clean-watched').checked = s.cleanWatched;
  showFolders(s);
}

for (const f of document.querySelectorAll('.ds-form')) f.addEventListener('change', async () => {
  try {
    dvr = await postJSON('/api/dvr/settings', {
      format: $('#ds-format').value, cutAds: $('#ds-cut').checked, keepOriginal: $('#ds-keep').checked,
      padBefore: Number($('#ds-before').value), padAfter: Number($('#ds-after').value),
      lowSpaceGB: Number($('#ds-low').value), cleanLow: $('#ds-clean-low').checked, cleanWatched: $('#ds-clean-watched').checked,
    });
  } catch (err) { $('#set-saved').hidden = false; $('#set-saved').textContent = err.message; clearTimeout(savedTimer); }
});

function fillOutside(o) {
  $('#lib-kind').value = o.kind;
  $('#lib-url').value = o.libUrl;
  $('#lib-key').value = '';
  $('#lib-key').placeholder = o.hasKey ? 'saved ✓ (leave blank to keep)' : '';
  $('#alert-url').value = '';
  $('#alert-url').placeholder = o.alertHost ? `saved ✓ (${o.alertHost}); leave blank to keep` : 'https://ntfy.sh/a-long-secret-topic';
  $('#alert-clear').hidden = !o.alertHost;
  $('#al-failed').checked = o.alerts.failed;
  $('#al-missed').checked = o.alerts.missed;
  $('#al-low').checked = o.alerts.lowSpace;
  $('#al-saved').checked = o.alerts.saved;
}

async function loadOutside() {
  try { fillOutside(await api('/api/outside')); } catch { /* shown as empty */ }
}

function state(id, text) { $(id).textContent = text; }

$('#lib-form').addEventListener('submit', async (e) => {
  e.preventDefault();
  try {
    fillOutside(await postJSON('/api/outside/library', { kind: $('#lib-kind').value, url: $('#lib-url').value, key: $('#lib-key').value }));
    state('#lib-state', 'Saved.');
  } catch (err) { state('#lib-state', err.message); }
});
$('#lib-test').addEventListener('click', async () => {
  state('#lib-state', 'Testing…');
  try {
    const r = await postJSON('/api/outside/library/test', {});
    state('#lib-state', `✓ Connected: ${r.libraries} ${r.libraries === 1 ? 'library' : 'libraries'} found`);
  } catch (err) { state('#lib-state', 'Not connected: ' + err.message + '. Save first if you changed anything.'); }
});

function alertBody(clear) {
  return { url: $('#alert-url').value, clear, failed: $('#al-failed').checked, missed: $('#al-missed').checked, lowSpace: $('#al-low').checked, saved: $('#al-saved').checked };
}
$('#alert-form').addEventListener('submit', async (e) => {
  e.preventDefault();
  try { fillOutside(await postJSON('/api/outside/alerts', alertBody(false))); state('#alert-state', 'Saved.'); } catch (err) { state('#alert-state', err.message); }
});
$('#alert-clear').addEventListener('click', async () => {
  try { fillOutside(await postJSON('/api/outside/alerts', alertBody(true))); state('#alert-state', 'Address removed.'); } catch (err) { state('#alert-state', err.message); }
});
$('#alert-test').addEventListener('click', async () => {
  state('#alert-state', 'Sending…');
  try { await postJSON('/api/outside/alerts/test', {}); state('#alert-state', '✓ Sent. Check your phone.'); } catch (err) { state('#alert-state', 'Not sent: ' + err.message); }
});

// Fill both pages before any change, so a save never sends empty boxes.
for (const p of ['recording', 'cleanup']) onPage(p, () => { if (dvr.settings) fillSettings(dvr.settings); });
onPage('library', loadOutside);
onPage('alerts', loadOutside);
// No Save buttons: a change saves (text boxes when left). The key and address are only sent when typed.
for (const f of ['#lib-form', '#alert-form']) $(f).addEventListener('change', () => $(f).requestSubmit());
