'use strict';
// Install app: one tap where the browser offers it; otherwise the steps for this
// browser. Chrome only installs from https, so on a plain http address the steps
// switch on a Chrome setting that treats this one address as safe.

let installEvt = null;
const installed = () => matchMedia('(display-mode: standalone)').matches || navigator.standalone === true;
const phone = /Android|iPhone|iPad|iPod/.test(navigator.userAgent);
const apple = /iPhone|iPad|iPod/.test(navigator.userAgent) || (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1);

function showInstall() { $('#install-btn').hidden = installed() || !(installEvt || phone); }

if ('serviceWorker' in navigator && isSecureContext) navigator.serviceWorker.register('/sw.js').catch(() => {});
addEventListener('beforeinstallprompt', (e) => { e.preventDefault(); installEvt = e; showInstall(); });
addEventListener('appinstalled', () => { installEvt = null; showInstall(); });
showInstall();

function copyField(id) {
  const f = $(id);
  f.select();
  f.setSelectionRange(0, f.value.length);
  // navigator.clipboard needs https; execCommand still copies on plain http.
  const ok = document.execCommand('copy');
  $('#inst-state').textContent = ok ? 'Copied.' : 'Select the text and copy it.';
}

$('#install-btn').addEventListener('click', async () => {
  if (installEvt) {
    installEvt.prompt();
    await installEvt.userChoice;
    installEvt = null;
    showInstall();
    return;
  }
  $('#inst-apple').hidden = !apple;
  $('#inst-http').hidden = apple || isSecureContext;
  $('#inst-menu').hidden = apple || !isSecureContext;
  $('#inst-addr').value = location.origin;
  $('#install').showModal();
});
$('#inst-copy-addr').addEventListener('click', () => copyField('#inst-addr'));
$('#inst-copy-flag').addEventListener('click', () => copyField('#inst-flag'));
