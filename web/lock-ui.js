'use strict';
// Settings for the channel PIN lock (lock.go).
let lockState = { on: false, channels: [] };

function renderLock() {
  $('#lock-state').textContent = lockState.on ? `The lock is on for ${lockState.channels.length} channel${lockState.channels.length === 1 ? '' : 's'}.` : 'The lock is off. Pick channels and a PIN to turn it on.';
  $('#lock-old-row').hidden = !lockState.on;
  $('#lock-off').hidden = !lockState.on;
  $('#lock-new-label').textContent = lockState.on ? 'New PIN (leave empty to keep it)' : 'PIN (4 to 8 digits)';
  $('#lock-list').replaceChildren(...channels.map((c) => {
    const l = el('label', 'check');
    const box = el('input');
    box.type = 'checkbox';
    box.value = c.GuideNumber;
    box.checked = lockState.channels.includes(c.GuideNumber);
    l.append(box, ` ${c.GuideNumber} ${c.GuideName}`);
    return l;
  }));
}

async function saveLock(off) {
  const body = {
    pin: $('#lock-old').value, newPin: $('#lock-new').value, off,
    channels: [...$('#lock-list').querySelectorAll('input:checked')].map((b) => b.value),
  };
  try {
    lockState = await postJSON('/api/lock', body);
    $('#lock-note').textContent = off ? 'The lock is off.' : 'Saved.';
    if (body.newPin) sessionStorage.setItem('signalhop.pin', body.newPin); // this tab already knows it
    $('#lock-old').value = $('#lock-new').value = '';
    renderLock();
  } catch (e) { $('#lock-note').textContent = e.message; }
}

async function loadLock() {
  try { lockState = await api('/api/lock'); } catch { /* shown as it was */ }
}
loadLock(); // the Settings list and downloads (play-rec.js) need to know
onPage('lock', () => loadLock().then(renderLock));
$('#lock-save').addEventListener('click', () => saveLock(false));
$('#lock-off').addEventListener('click', () => { if (confirm('Turn the channel lock off?')) saveLock(true); });
