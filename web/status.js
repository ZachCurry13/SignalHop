'use strict';
// What the tuners are doing, asked every 5 seconds: the tuner badge, the signal of the
// channel being watched, how many watch it, and the keep-alive of a paused viewer.

// signalLevel turns a quality percentage into good / fair / poor.
function signalLevel(q) {
  return q >= 80 ? 'good' : q >= 60 ? 'fair' : 'poor';
}

function showSignal(status) {
  const t = current && session ? (status.tuners || []).find((x) => x.channel === current) : null;
  const pill = $('#sig');
  pill.hidden = !t;
  if (!t) return;
  $('#sig-text').textContent = `Signal ${t.strength}% · Quality ${t.quality}%`;
  pill.className = 'sig ' + signalLevel(t.quality);
  const lit = Math.ceil(t.quality / 25);
  pill.querySelectorAll('.bars i').forEach((bar, i) => bar.classList.toggle('lit', i < lit));
  checkWeak(t);
}

async function pollTuners() {
  const keep = session && video.paused && tv.playlist ? '&paused=' + session : ''; // paused viewers keep their place
  if (document.hidden && !keep) return; // a paused viewer in a background tab still needs its keep-alive
  try {
    const status = await api('/api/status' + (session ? '?me=' + session + keep : ''));
    const { inUse, total } = status;
    tunerTotal = total || tunerTotal;
    badge.textContent = `${inUse}/${total} Tuners In Use`;
    badge.className = 'badge' + (inUse === 0 ? '' : inUse >= total ? ' full' : ' busy');
    showSignal(status);
    renderUsage(status);
    showViewers(status);
    checkVersion(status.version);
    warnRecording(status);
  } catch (e) {
    badge.textContent = e.offline ? 'No answer' : 'Tuner offline';
    badge.className = 'badge unknown';
    $('#sig').hidden = true;
  }
}

// How many SignalHop viewers (this one included) and Plex streams share the channel's tuner.
function showViewers(status) {
  const t = !tv.rec && (status.tuners || []).find((x) => x.channel === current && x.shared);
  $('#viewers').hidden = !t;
  if (t) $('#viewers').textContent = `👁 ${t.shared} watching`;
  const on = !tv.rec && current && behindLive() < 30 && (guideData[current] || [])[0]; // the score now would spoil an earlier picture
  scoreWatch(on ? current : '', on && on.title, window.scoreMode);
}

document.addEventListener('visibilitychange', pollTuners);
pollTuners();
setInterval(pollTuners, 5000);
