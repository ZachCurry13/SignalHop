'use strict';
// Player extras: notices, previous channel, picture-in-picture, sleep timer,
// reconnecting after a drop, and warnings for a weak signal or a slow connection.

// Notices show over the picture, or over the screen that is open, which would hide them.
function placeToasts() {
  (document.activeElement?.closest('dialog[open]') || document.querySelector('dialog[open]') || $('#stage')).append($('#toasts'));
}
document.addEventListener('close', placeToasts, true);

function untoast(key) { $('#toasts').querySelector(`[data-key="${key}"]`)?.remove(); }

// toast shows one notice per key for 20 seconds, or until it is dismissed; action is [label, function].
function toast(key, text, kind = 'warning', action = null, stay = false) {
  placeToasts();
  untoast(key);
  const box = document.createElement('div');
  box.className = 'toast ' + kind;
  box.dataset.key = key;
  box.append(text);
  if (action) {
    const b = document.createElement('button');
    b.type = 'button';
    b.textContent = action[0];
    b.addEventListener('click', () => { box.remove(); action[1](); });
    box.append(b);
  }
  const x = document.createElement('button');
  x.type = 'button';
  x.className = 'x';
  x.textContent = '✕';
  x.setAttribute('aria-label', 'Dismiss');
  x.addEventListener('click', () => box.remove());
  box.append(x);
  $('#toasts').append(box);
  if (!stay) setTimeout(() => box.remove(), 20000);
}

// Previous channel
function renderPrev() {
  const b = $('#prev-btn');
  b.hidden = !previous || previous === current;
  b.textContent = '↩ ' + previous;
}
$('#prev-btn').addEventListener('click', () => previous && play(previous));

// Picture-in-picture (Safari on iPhone uses its own call)
const pipOK = document.pictureInPictureEnabled || video.webkitSupportsPresentationMode?.('picture-in-picture');
$('#pip-btn').hidden = !pipOK;
$('#pip-btn').addEventListener('click', async () => {
  try {
    if (document.pictureInPictureElement) await document.exitPictureInPicture();
    else if (video.requestPictureInPicture) await video.requestPictureInPicture();
    else video.webkitSetPresentationMode('picture-in-picture');
  } catch (e) {
    toast('pip', 'Picture-in-picture did not start: ' + e.message, 'info');
  }
});

// Sleep timer: stops playback and frees the tuner after a while or when the show ends.
const sleepSteps = [0, 30, 60, 90, 'end'];
let sleepStep = 0;
let sleepAt = 0; // ms timestamp; 0 = off
function sleepLabel() {
  if (!sleepAt) return 'Sleep: off';
  return 'Sleep: ' + Math.max(1, Math.round((sleepAt - Date.now()) / 60000)) + ' min';
}
$('#sleep-btn').addEventListener('click', () => {
  sleepStep = (sleepStep + 1) % sleepSteps.length;
  let step = sleepSteps[sleepStep];
  if (step === 'end') {
    const now = (guideData[current] || []).find((p) => p.end * 1000 > Date.now());
    if (!now) { sleepStep = 0; step = 0; toast('sleep', 'No show end time for this channel, so the sleep timer is off.', 'info'); }
    else sleepAt = now.end * 1000;
  }
  if (step !== 'end') sleepAt = step ? Date.now() + step * 60000 : 0;
  $('#sleep-btn').textContent = sleepStep === 4 && sleepAt ? 'Sleep: end of show' : sleepLabel();
  $('#sleep-btn').setAttribute('aria-pressed', sleepAt ? 'true' : 'false');
});
setInterval(() => {
  if (!sleepAt) return;
  if (Date.now() < sleepAt) {
    if (sleepStep !== 4) $('#sleep-btn').textContent = sleepLabel();
    return;
  }
  sleepAt = 0;
  sleepStep = 0;
  $('#sleep-btn').textContent = 'Sleep: off';
  $('#sleep-btn').setAttribute('aria-pressed', 'false');
  if (mvActive()) mvExit(false);
  halt();
  markCurrent();
  showOverlay({ hint: 'The sleep timer stopped playback. Pick a channel to watch again.' });
  pollTuners();
}, 15000);

// Reconnect a channel or recording after its stream dropped, with longer and longer waits:
// 6 tries in about 45 seconds, enough for a restart. Counted afresh once video plays again.
let retryFor = 0; // the start this was last done for: one drop can report several errors
function reconnect(why = 'The stream dropped') {
  if (!replay || tv.pausedAt || retryFor === playToken) return; // paused: pressing play finds out and comes back here
  retryFor = playToken;
  why = why.replace(/\.?$/, '.');
  if (reconnects >= 6) {
    gaveUp = true;
    stopRewind();
    showOverlay({ message: why + ' Six tries did not bring it back. Pick the channel or recording again to retry.' });
    return;
  }
  reconnects++;
  showOverlay({ spinner: true, hint: `${why} Trying again (${reconnects} of 6)…` });
  const token = playToken;
  setTimeout(() => {
    if (token !== playToken || !replay) return;
    const tries = reconnects;
    replay(); // counts from zero, as something picked by hand does
    reconnects = tries;
  }, reconnects * 2000);
}
video.addEventListener('error', () => { if (video.getAttribute('src')) reconnect(); }); // Safari's own player
video.addEventListener('ended', () => { // live TV has no end: the tuner's stream stopped
  if (tv.rec) return;
  tv.pausedAt = 0;
  reconnect();
});

// Weak signal while watching: one notice per channel.
const warnedWeak = new Set();
function checkWeak(t) {
  if (!t || t.quality >= 60 || warnedWeak.has(current)) return;
  warnedWeak.add(current);
  toast('weak', `Weak signal: quality ${t.quality}%. The picture may break up.`, 'warning', ['Open Antenna', openAntenna]);
}

// Slow connection: 3 stalls within a minute offer the next lower quality.
let stalls = [];
let watching = false;
video.addEventListener('playing', () => { watching = true; reconnects = 0; gaveUp = false; });
video.addEventListener('emptied', () => { watching = false; stalls = []; });
video.addEventListener('waiting', () => {
  if (!watching || quality === 'audio') return;
  const now = Date.now();
  stalls = [...stalls.filter((t) => now - t < 60000), now];
  if (stalls.length < 3) return;
  stalls = [];
  const [name, lower, label] = quality === 'high' ? ['High', 'mobile', 'Switch to Mobile'] : ['Mobile', 'audio', 'Switch to sound only'];
  toast('slow', `The connection is too slow for ${name} quality.`, 'info', [label, () => { setQuality(lower); if (replay) replay(); }]);
});
