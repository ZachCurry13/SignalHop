'use strict';
// ⚙ Settings → Tuner and playback → Scan for channels (scan.go). The channel list
// reloads by itself when the scan ends.
let scanTimer = 0;

async function scanState() {
  clearTimeout(scanTimer);
  try {
    const s = await api('/api/tuner/scan');
    const on = !!s.scanning;
    $('#scan-meter').hidden = !on;
    $('#scan-fill').style.width = (s.progress || 0) + '%';
    $('#scan-go').textContent = on ? 'Stop scan' : 'Start scan';
    if (on) {
      $('#scan-note').textContent = `Scanning… ${s.progress || 0}% · ${s.found || 0} channels found so far`;
      scanTimer = setTimeout(scanState, 2000);
    } else if (scanState.was) {
      $('#scan-note').textContent = `Scan finished: ${s.found || 0} channels. Reloading the channel list…`;
      loadChannels(true);
    }
    scanState.was = on;
  } catch (e) { $('#scan-note').textContent = e.message; }
}

$('#scan-go').addEventListener('click', async () => {
  const stop = $('#scan-go').textContent === 'Stop scan';
  if (!stop && !confirm('Scan for channels? Watching stops on every device for a few minutes.')) return;
  try {
    await postJSON('/api/tuner/scan', { source: stop ? 'abort' : $('#scan-src').value });
    $('#scan-note').textContent = stop ? 'Scan stopped.' : 'Starting the scan…';
    scanState.was = !stop;
    setTimeout(scanState, 1500);
  } catch (e) { $('#scan-note').textContent = e.message; }
});
$('#tuner-btn').addEventListener('click', scanState);
