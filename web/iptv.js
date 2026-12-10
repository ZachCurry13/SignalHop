'use strict';
// Tuner panel: links that let other apps (VLC, Kodi, TiviMate…) watch, with a secret key.

function showIPTV(v) {
  $('#iptv-on').checked = v.on;
  $('#iptv-links').hidden = !v.on;
  $('#iptv-m3u').value = v.playlist || '';
  $('#iptv-xml').value = v.guide || '';
}
async function setIPTV(body) {
  try { showIPTV(await postJSON('/api/iptv', body)); } catch (e) { $('#tuner-msg').hidden = false; $('#tuner-msg').textContent = e.message; }
}

$('#iptv-on').addEventListener('change', (e) => setIPTV({ on: e.target.checked }));
$('#iptv-renew').addEventListener('click', () => {
  if (confirm('Make new links? Apps using the old links stop working until you paste the new ones.')) setIPTV({ on: true, renew: true });
});
for (const b of document.querySelectorAll('[data-copy]')) {
  b.addEventListener('click', async () => {
    const input = $('#' + b.dataset.copy);
    try { await navigator.clipboard.writeText(input.value); } catch { input.select(); document.execCommand('copy'); } // http pages may lack the clipboard API
    b.textContent = 'Copied';
    setTimeout(() => { b.textContent = 'Copy'; }, 1500);
  });
}
$('#tuner-btn').addEventListener('click', () => api('/api/iptv').then(showIPTV).catch(() => {}));
