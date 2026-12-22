'use strict';
// Playing a recording in the page's player, and saving one on this device.

async function playRecording(rec, offset = 0) {
  offset = Math.max(0, Number(offset) || 0); // a recording never watched has no saved position
  if (mvActive()) mvExit(false); // Multiview covers the player
  const token = picked(() => playRecording(rec, tv.at));
  current = null;
  markCurrent();
  teardownPlayer();
  tv.at = offset;
  recDlg.close();
  showOverlay({ spinner: true, hint: 'Opening ' + rec.title + '…' });
  try {
    const res = await openStream({ recording: rec.id, offset });
    if (token !== playToken) { stop(res.session); return; }
    session = res.session;
    tracks = [];
    startRewind(res, rec, offset);
    renderControls();
    loadCues(rec);
    $('#playing-title').hidden = false;
    $('#playing-title').textContent = '▶ ' + rec.title + (rec.episodeNumber ? ' · ' + rec.episodeNumber : '');
    attach(res.playlist);
  } catch (e) {
    if (token === playToken) playFailed(e);
  }
}

// download saves a recording or clip on this device. With the channel lock on it first gets
// a ticket with the PIN, so the PIN is never part of an address (dvr_download.go).
async function download(id, small = false) {
  let ticket = '';
  if (lockState.on) {
    try {
      ticket = (await postJSON(`/api/dvr/jobs/${id}/ticket`, { pin: sessionStorage.getItem('signalhop.pin') || '' })).ticket;
    } catch (e) {
      if (!askPin(e, () => download(id, small))) toast('rec', e.message);
      return;
    }
  }
  const a = el('a');
  a.href = `/api/dvr/jobs/${id}/download?ticket=${ticket}` + (small ? '&size=small' : '');
  a.download = '';
  document.body.append(a);
  a.click();
  a.remove();
  if (small) toast('rec', 'The smaller copy is made while it downloads, so it takes a while.', 'info');
}

// downloadMenu offers the recording as is, or a smaller copy for a phone.
function downloadMenu(j) {
  const sel = el('select', 'icon-btn');
  sel.setAttribute('aria-label', 'Download ' + j.title);
  sel.append(new Option('Download…', ''), new Option('Full size' + (j.size ? ' (' + gb(j.size) + ')' : ''), 'full'), new Option('Smaller, for a phone', 'small'));
  sel.addEventListener('change', () => {
    if (!sel.value) return;
    download(j.id, sel.value === 'small');
    sel.value = '';
  });
  return sel;
}
