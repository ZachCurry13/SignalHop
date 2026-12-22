'use strict';
// Antenna screen: live signal meters for aiming, and a check of every station.
const ant = $('#antenna');
let antChannel = null;   // station being measured
let antTuned = false;    // true when this screen switched the tuner to tune-only mode
let antTimer = null;
let peaks = {};
let scanning = false;
let toneCtx = null;
let readings = [];        // last 2 minutes of readings for the graph

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

// One station per broadcaster: the first subchannel of each major number.
function stations() {
  const seen = new Set();
  return channels.filter((c) => {
    const major = c.GuideNumber.split('.')[0];
    if (seen.has(major)) return false;
    seen.add(major);
    return true;
  });
}

function setMeter(id, value) {
  const box = $('#' + id);
  const val = box.querySelector('.val');
  const fill = box.querySelector('.fill');
  if (value == null) {
    val.textContent = '–';
    val.className = 'val';
    fill.style.width = '0';
    return;
  }
  peaks[id] = Math.max(peaks[id] || 0, value);
  const level = id === 'm-strength' ? (value >= 60 ? 'good' : value >= 40 ? 'fair' : 'poor') : signalLevel(value);
  val.textContent = value + '%';
  val.className = 'val ' + level;
  fill.className = 'fill ' + level;
  fill.style.width = value + '%';
  box.querySelector('.peak').style.left = `calc(${peaks[id]}% - 2px)`;
  box.querySelector('.peak-text').textContent = 'peak ' + peaks[id] + '%';
}

// drawGraph plots quality and strength for the last 120 readings (one per second), 0–100% mapped to y 95–5.
function drawGraph() {
  const pts = (key) => readings.map((h, i) => `${i + 120 - readings.length},${95 - h[key] * 0.9}`).join(' ');
  $('#ant-graph .quality').setAttribute('points', pts('q'));
  $('#ant-graph .strength').setAttribute('points', pts('s'));
}

function resetPeaks() {
  peaks = {};
  readings = [];
  drawGraph();
  for (const id of ['m-strength', 'm-quality', 'm-symbol']) {
    $('#' + id + ' .peak').style.left = '-10px';
    $('#' + id + ' .peak-text').textContent = '';
  }
}

function beep(q) {
  if (!toneCtx) return;
  const osc = toneCtx.createOscillator();
  const gain = toneCtx.createGain();
  osc.frequency.value = 220 + q * 8; // higher pitch = better quality
  gain.gain.setValueAtTime(0.08, toneCtx.currentTime);
  gain.gain.exponentialRampToValueAtTime(0.001, toneCtx.currentTime + 0.25);
  osc.connect(gain).connect(toneCtx.destination);
  osc.start();
  osc.stop(toneCtx.currentTime + 0.25);
}

async function readSignal(num) {
  const status = await api('/api/status' + (session ? '?keep=' + session : ''));
  return (status.tuners || []).find((t) => t.channel === num);
}

async function antTick() {
  if (scanning || !ant.open) return;
  try {
    const t = await readSignal(antChannel);
    $('#ant-where').textContent = t
      ? `${t.resource.replace('tuner', 'tuner ')} · ${Math.round(t.frequency / 1e6)} MHz`
      : 'Waiting for the tuner…';
    setMeter('m-strength', t ? t.strength : null);
    setMeter('m-quality', t ? t.quality : null);
    setMeter('m-symbol', t ? t.symbol : null);
    if (t) {
      beep(t.quality);
      readings = [...readings, { q: t.quality, s: t.strength }].slice(-120);
      drawGraph();
    }
  } catch (e) {
    $('#ant-where').textContent = e.message;
  }
}

// takeTuner ends the picture, or a channel still being opened; closing this screen brings it back.
function takeTuner() {
  teardownPlayer();
  stopRewind();
  antTuned = true;
  return ++playToken;
}

// tuneAntenna holds a station on a tuner without playing video.
async function tuneAntenna(num) {
  antChannel = num;
  resetPeaks();
  showSignalHistory(num);
  if (num === current && session && !antTuned) return; // the playing video already holds it
  const token = takeTuner();
  $('#ant-where').textContent = 'Tuning…';
  try {
    const res = await openStream({ channel: num, quality: 'antenna' });
    if (token !== playToken) { stop(res.session); return; } // another station, or closed meanwhile
    session = res.session;
  } catch (e) {
    if (token === playToken) $('#ant-where').textContent = e.message;
  }
}

function openAntenna() {
  if (!channels.length) return;
  antTuned = false;
  const sel = $('#ant-channel');
  sel.replaceChildren(...stations().map((c) => new Option(`${c.GuideNumber} ${c.GuideName}`, c.GuideNumber)));
  const start = current && [...sel.options].some((o) => o.value === current) ? current : sel.options[0].value;
  sel.value = start;
  showScan(false);
  ant.showModal();
  tuneAntenna(start);
  clearInterval(antTimer);
  antTimer = setInterval(antTick, 1000);
  antTick();
}

ant.addEventListener('close', () => {
  clearInterval(antTimer);
  scanning = false;
  if (!antTuned) return;
  antTuned = false;
  if (replay) replay(); else halt();
});

$('#antenna-btn').addEventListener('click', openAntenna);
$('#sig').addEventListener('click', openAntenna);
$('#ant-done').addEventListener('click', () => ant.close());
$('#ant-channel').addEventListener('change', (e) => tuneAntenna(e.target.value));
$('#ant-reset').addEventListener('click', resetPeaks);
$('#ant-tone').addEventListener('click', (e) => {
  toneCtx = toneCtx ? (toneCtx.close(), null) : new AudioContext(); // must start from a tap
  e.target.textContent = 'Tone: ' + (toneCtx ? 'on' : 'off');
  e.target.setAttribute('aria-pressed', toneCtx ? 'true' : 'false');
});
