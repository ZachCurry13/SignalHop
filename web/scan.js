'use strict';
// "Check all stations": tunes one channel per station in turn and compares with the last check.
function showScan(on) {
  $('#ant-live').hidden = on;
  $('#ant-scan-view').hidden = !on;
  if (on) renderSpots();
}

async function checkAll() {
  showScan(true);
  scanning = true;
  const list = stations();
  const before = JSON.parse(localStorage.getItem('signalhop.scan') || 'null');
  const results = [];
  const started = Date.now();
  const token = takeTuner();
  $('#scan-rows').replaceChildren();
  $('#overall').hidden = $('#spot-form').hidden = true;
  for (const [i, c] of list.entries()) {
    if (!scanning) return;
    $('#scan-summary').textContent = `Checking ${i + 1} of ${list.length}: ${c.GuideNumber} ${c.GuideName}…`;
    let t = null;
    for (let attempt = 0; attempt < 2 && !(t && t.quality > 0); attempt++) { // one retry: switching can briefly fail
      if (token !== playToken) return; // the screen was closed
      try {
        const res = await openStream({ channel: c.GuideNumber, quality: 'antenna' });
        if (token !== playToken) { stop(res.session); return; }
        session = res.session;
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
  showOverall(results, before);
}

// overallScore is the average quality of all stations; a station that doesn't lock counts as 0.
function overallScore(results) {
  if (!results || !results.length) return 0;
  return Math.round(results.reduce((sum, r) => sum + (r.lock ? r.quality : 0), 0) / results.length);
}

function loadSpots() { return JSON.parse(localStorage.getItem('signalhop.spots') || '[]'); }
function saveSpots(spots) { localStorage.setItem('signalhop.spots', JSON.stringify(spots.slice(-20))); }

function showOverall(results, before) {
  const score = overallScore(results);
  const locked = results.filter((r) => r.lock).length;
  const spots = loadSpots();
  const best = spots.every((p) => score >= p.overall);
  spots.push({ name: 'Check at ' + new Date().toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' }), time: Date.now(), overall: score, locked, total: results.length });
  saveSpots(spots);
  const level = signalLevel(score);
  $('#overall-val').textContent = score + '%';
  $('#overall-val').className = 'val ' + level;
  $('#overall-fill').className = 'fill ' + level;
  $('#overall-fill').style.width = score + '%';
  const parts = [`${locked} of ${results.length} stations locked`];
  if (before && before.results) {
    const d = score - overallScore(before.results);
    parts.push(d > 0 ? `▲ ${d} vs last check` : d < 0 ? `▼ ${-d} vs last check` : 'same as last check');
  }
  if (best && spots.length > 1) parts.push('best so far');
  $('#overall-sub').textContent = parts.join(' · ');
  $('#spot-name').value = '';
  $('#overall').hidden = $('#spot-form').hidden = false;
  renderSpots();
}

// renderSpots ranks every saved check, best first.
function renderSpots() {
  const spots = loadSpots();
  $('#spots-box').hidden = !spots.length;
  const ranked = [...spots].sort((a, b) => b.overall - a.overall || b.locked - a.locked);
  $('#spot-rows').replaceChildren(...ranked.slice(0, 10).map((p, i) => {
    const tr = document.createElement('tr');
    if (i === 0 && spots.length > 1) tr.className = 'best';
    for (const [text, cls] of [[i + 1], [p.name, 'name'], [p.overall + '%', signalLevel(p.overall)], [`${p.locked}/${p.total}`]]) {
      const td = document.createElement('td');
      td.textContent = text;
      if (cls) td.className = cls;
      tr.append(td);
    }
    return tr;
  }));
}

$('#spot-form').addEventListener('submit', (e) => {
  e.preventDefault();
  const name = $('#spot-name').value.trim();
  const spots = loadSpots();
  if (!name || !spots.length) return;
  spots[spots.length - 1].name = name; // names the check just finished
  saveSpots(spots);
  $('#spot-form').hidden = true;
  renderSpots();
});
$('#spots-clear').addEventListener('click', () => {
  if (!confirm('Clear all saved antenna spots in this browser?')) return;
  localStorage.removeItem('signalhop.spots');
  renderSpots();
});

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
