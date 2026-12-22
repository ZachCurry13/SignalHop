'use strict';
// Settings (parts/settings.html): a list of topics, each opening one page. Phones show
// the list or a page; wide screens show both side by side. Pages load their values
// when opened (onPage in app.js) and save each change at once, so there's no Save button.
const setDlg = $('#settings');

function showPage(name) {
  $('#set-saved').hidden = true;
  untoast('set');
  setDlg.querySelectorAll('.set-page').forEach((p) => { p.hidden = p.dataset.page !== name; });
  setDlg.querySelectorAll('.set-row[data-page]').forEach((r) => r.setAttribute('aria-current', r.dataset.page === name ? 'page' : 'false'));
  setDlg.classList.toggle('paged', !!name);
  if (name) {
    document.dispatchEvent(new CustomEvent('setpage', { detail: name }));
    const head = setDlg.querySelector(`.set-page[data-page="${name}"] h3`);
    if (head) head.scrollIntoView({ block: 'nearest' });
  }
}

function settingsStatus() {
  const gb = (b) => b >= 1e12 ? (b / 1e12).toFixed(1) + ' TB' : Math.round(b / 1e9) + ' GB';
  const tuner = $('#tuner-btn').textContent.replace(/^Tuner: /, '');
  const ok = tuner !== 'none';
  $('#set-status').replaceChildren(
    el('b', ok ? 'ok' : 'warn', ok ? `● ${tuner} connected` : '● No tuner found yet'),
    el('span', '', `${tunerTotal} tuners · ${channels.length} channels`),
    el('span', '', (dvr.enabled ? `Recordings: ${gb(dvr.free || 0)} free` : 'Recording is off') + ` · SignalHop ${$('#version').textContent}`));
  $('#set-tuner').textContent = ok ? tuner : 'No tuner found yet';
  $('#set-people').textContent = profileName || 'Just this device';
  $('#set-lock').textContent = lockState.on ? `On for ${lockState.channels.length} channel${lockState.channels.length === 1 ? '' : 's'}` : 'Off';
  $('#set-about').textContent = $('#version').textContent;
  $('#set-rec-on').hidden = !dvr.enabled;
  $('#set-rec-off').hidden = dvr.enabled;
  $('#set-rec').textContent = dvr.off || 'Recording is off.';
  if (dvr.enabled && dvr.settings) {
    const s = dvr.settings;
    $('#set-rec-sub').textContent = `${s.format === 'av1' ? 'AV1' : 'As broadcast'} · ${s.padBefore} min early, ${s.padAfter} min late`;
  }
  showFound();
}

// page: open straight at that page; none opens the list (and the first page on wide screens).
function openSettings(page) {
  settingsStatus();
  loadLock().then(settingsStatus); // another device may have changed it
  if (!setDlg.open) setDlg.showModal();
  showPage(page || (matchMedia('(min-width: 900px)').matches ? 'look' : ''));
}

setDlg.querySelectorAll('.set-row[data-page]').forEach((r) => r.addEventListener('click', () => showPage(r.dataset.page)));
setDlg.querySelectorAll('.set-back').forEach((b) => b.addEventListener('click', () => { showPage(''); settingsStatus(); }));

let savedTimer = 0;
function savedNote() {
  if (!setDlg.open) return;
  const n = $('#set-saved');
  untoast('set');
  n.hidden = false;
  clearTimeout(savedTimer);
  savedTimer = setTimeout(() => { n.hidden = true; }, 1800);
}
document.addEventListener('saved', savedNote);
// saveFailed says why a change was not saved.
function saveFailed(text) {
  $('#set-saved').hidden = true;
  toast('set', text);
}
for (const id of ['#theme', '#text-size', '#stats-on']) $(id).addEventListener('change', savedNote); // kept in this browser
