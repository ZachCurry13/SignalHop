'use strict';
// "Check all stations": tunes one channel per station in turn and compares with the last check.
function showScan(on) {
  $('#ant-live').hidden = on;
  $('#ant-scan-view').hidden = !on;
}

async function checkAll() {
  showScan(true);
  scanning = true;
  const list = stations();
  const before = JSON.parse(localStorage.getItem('signalhop.scan') || 'null');
  const results = [];
  const started = Date.now();
  $('#scan-rows').replaceChildren();
  for (const [i, c] of list.entries()) {
    if (!scanning) return;
    $('#scan-summary').textContent = `Checking ${i + 1} of ${list.length}: ${c.GuideNumber} ${c.GuideName}…`;
    let t = null;
    for (let attempt = 0; attempt < 2 && !(t && t.quality > 0); attempt++) { // one retry: switching can briefly fail
      try {
        const res = await postJSON('/api/play', { session, channel: c.GuideNumber, quality: 'antenna' });
        session = res.session;
        antTuned = true;
        await sleep(2000); // give the tuner time to lock and settle
        t = await readSignal(c.GuideNumber);
      } catch { await sleep(1000); }
    }
    results.push({ num: c.GuideNumber, name: c.GuideName, quality: t ? t.quality : 0, strength: t ? t.strength : 0, lock: !!t && t.quality > 0 });
    renderScan(results, before);
  }
  scanning = false;
  const secs = Math.round((Date.now() - started) / 1000);
  const ago = before ? `Compared with the check ${Math.round((Date.now() - before.time) / 60000)} min ago.` : 'Check again after moving the antenna to compare.';
  $('#scan-summary').textContent = `Checked ${results.length} stations in ${secs} s. ${ago}`;
  localStorage.setItem('signalhop.scan', JSON.stringify({ time: Date.now(), results }));
}

function renderScan(results, before) {
  const prev = Object.fromEntries(((before && before.results) || []).map((r) => [r.num, r]));
  $('#scan-rows').replaceChildren(...results.map((r) => {
    const tr = document.createElement('tr');
    const cell = (text, cls) => { const td = document.createElement('td'); td.textContent = text; if (cls) td.className = cls; return td; };
    const q = document.createElement('td');
    if (r.lock) {
      const bar = document.createElement('span');
      bar.className = 'mini';
      const b = document.createElement('b');
      b.className = 'fill ' + signalLevel(r.quality);
      b.style.width = r.quality + '%';
      bar.append(b);
      q.append(bar, r.quality + '%');
    } else {
      q.textContent = 'No lock';
      q.className = 'poor';
    }
    const p = prev[r.num];
    let change = '', cls = '';
    if (p) {
      if (p.lock && !r.lock) { change = 'lost'; cls = 'delta-down'; }
      else if (!p.lock && r.lock) { change = 'new'; cls = 'delta-up'; }
      else if (r.lock) {
        const d = r.quality - p.quality;
        change = d > 0 ? '▲ ' + d : d < 0 ? '▼ ' + -d : '0';
        cls = d > 0 ? 'delta-up' : d < 0 ? 'delta-down' : '';
      }
    }
    tr.append(cell(`${r.num.split('.')[0]} ${r.name}`, 'name'), q, cell(r.strength + '%'), cell(change, cls));
    return tr;
  }));
}

$('#ant-scan').addEventListener('click', checkAll);
$('#scan-again').addEventListener('click', checkAll);
$('#scan-back').addEventListener('click', () => { scanning = false; showScan(false); tuneAntenna($('#ant-channel').value); });
