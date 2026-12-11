'use strict';
// The bottom bar (phones) and the Settings panel. Each button presses the matching
// top-bar button, which may be hidden (phone.css), so every feature keeps one code path.

const press = (id) => $('#' + id).click();
function go(target) {
  document.querySelectorAll('dialog[open]').forEach((d) => d.close());
  if (target === 'watch') { scrollTo({ top: 0, behavior: 'smooth' }); return; }
  if (target === 'settings') { openSettings(); return; }
  if (target === 'rec-rules') {
    if (!dvr.enabled) { openSettings(); return; }
    press('rec-btn'); recDlg.querySelector('[data-tab=rules]').click(); return;
  }
  if (target === 'lib-form') {
    if (!dvr.enabled) { $('#settings').showModal(); $('#set-lib').textContent = 'Needs recording: ' + (dvr.off || 'recording is off.'); return; }
    press('rec-btn'); recDlg.querySelector('[data-tab=rules]').click(); $('#lib-form').scrollIntoView({ block: 'start' }); return;
  }
  if (target === 'ai-set' || target === 'iptv') { press('tuner-btn'); $('#' + target).scrollIntoView({ block: 'start' }); return; }
  press(target);
}
document.querySelectorAll('[data-go]').forEach((b) => b.addEventListener('click', () => go(b.dataset.go)));

function openSettings() {
  $('#set-tuner').textContent = $('#tuner-btn').textContent + ' · theme, hardware encoding';
  $('#set-rec').textContent = dvr.enabled ? 'Library folders, padding, ad cutting, space' : (dvr.off || 'Recording is off.');
  showFound();
  $('#settings').showModal();
}

// Recording off, but other folders are mounted: offer to record in one (dvr_folder.go).
function showFound() {
  const box = $('#set-found');
  const found = !dvr.enabled && dvr.found ? dvr.found : [];
  box.hidden = !found.length;
  box.replaceChildren(...found.map((p) => {
    const b = el('button', 'icon-btn main-btn', `Record in ${p}`);
    b.type = 'button';
    b.addEventListener('click', async () => {
      if (!confirm(`Record in ${p}? SignalHop restarts to start recording there; anything playing stops for a few seconds.`)) return;
      try {
        await postJSON('/api/dvr/folder', { path: p });
        $('#set-rec').textContent = 'Restarting… the page reloads by itself.';
        setTimeout(() => location.reload(), 6000);
      } catch (e) { $('#set-rec').textContent = e.message; }
    });
    return b;
  }));
  if (found.length) box.prepend(el('p', 'hint', 'Found folders SignalHop can write to:'));
}

// A bottom-bar or Settings button shows only while its top-bar button would.
function mirror() {
  document.querySelectorAll('[data-go]').forEach((b) => {
    const src = document.getElementById(b.dataset.go);
    if (src && src.tagName === 'BUTTON') b.hidden = src.hidden;
  });
}
const watched = ['rec-btn', 'install-btn', 'antenna-btn', 'mv-btn'].map((id) => document.getElementById(id)).filter(Boolean);
const obs = new MutationObserver(mirror);
watched.forEach((e) => obs.observe(e, { attributes: true, attributeFilter: ['hidden'] }));
mirror();
