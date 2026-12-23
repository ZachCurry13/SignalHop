'use strict';
// Stats for nerds (stats.go): what the broadcast sends, what SignalHop makes of it and
// what this device plays. Switched on per device in Settings → Playback.
const statsBox = $('#stats');
let statsTimer = 0, statsLast = null; // last tuner byte count and time, for the incoming rate

const mbps = (bits) => bits >= 1e6 ? (bits / 1e6).toFixed(1) + ' Mb/s' : Math.round(bits / 1e3) + ' kb/s';
const codecName = { mpeg2video: 'MPEG-2', h264: 'H.264', hevc: 'HEVC', ac3: 'Dolby Digital (AC-3)', eac3: 'Dolby Digital Plus', aac: 'AAC', mp2: 'MPEG audio' };
const nice = (c) => codecName[c] || c;

async function statsTick() {
  if (!session || !(current || tv.rec)) { statsBox.hidden = true; return; }
  let s;
  try { s = await api('/api/stats?session=' + encodeURIComponent(session)); } catch { statsBox.hidden = true; return; }
  const rows = [];
  const v = s.video;
  let rate = '';
  if (s.tunerBytes) {
    const now = performance.now();
    if (statsLast && statsLast.ch === s.channel && s.tunerBytes > statsLast.b) rate = ' · ' + mbps((s.tunerBytes - statsLast.b) * 8 / ((now - statsLast.t) / 1000));
    statsLast = { ch: s.channel, b: s.tunerBytes, t: now };
  }
  rows.push(['Broadcast', v ? `${v.width}×${v.height}${v.interlaced ? 'i' : 'p'} ${v.fps ? v.fps + ' fps' : ''} · ${nice(v.codec)}${rate}` : (s.recording ? 'a recording' : '…')]);
  const a = s.audio[audio] || s.audio[0];
  if (a) rows.push(['Sound', `${nice(a.codec)} ${a.channels}${a.kbps ? ' · ' + a.kbps + ' kb/s' : ''}${s.audio.length > 1 ? ` · track ${audio + 1} of ${s.audio.length}` : ''}`]);
  const sig = $('#sig').hidden ? '' : $('#sig-text').textContent.replace(/^Signal /, '');
  if (sig) rows.push(['Signal', sig]);
  rows.push(['SignalHop', `${{ mobile: 'Mobile', audio: 'Audio only' }[s.quality] || 'High'}${s.quality === 'audio' ? '' : ' quality'} · converted on the ${s.gpu ? 'GPU' : 'processor'}${s.rewind ? ` · ${Math.round(s.rewind / 60)} min rewind` : ''}`]);
  const lvl = hls && hls.levels && hls.levels[hls.currentLevel];
  const q = video.getVideoPlaybackQuality ? video.getVideoPlaybackQuality() : null;
  const buf = video.buffered.length ? video.buffered.end(video.buffered.length - 1) - video.currentTime : 0;
  rows.push(['This device', [
    video.videoWidth ? `${video.videoWidth}×${video.videoHeight}` : '',
    lvl && lvl.bitrate ? mbps(lvl.bitrate) + ' stream' : '',
    hls && hls.bandwidthEstimate ? 'network ' + mbps(hls.bandwidthEstimate) : '',
    `buffer ${Math.max(0, buf).toFixed(1)} s`,
    q ? `dropped ${q.droppedVideoFrames} of ${q.totalVideoFrames} frames` : '',
  ].filter(Boolean).join(' · ')]);
  statsBox.replaceChildren(...rows.map(([k, val]) => { const d = el('div', '', ''); d.append(el('b', '', k + ' '), val); return d; }));
  statsBox.hidden = false;
}

function statsOn(on) {
  localStorage.setItem('signalhop.stats', on ? '1' : '');
  $('#stats-on').checked = on;
  clearInterval(statsTimer);
  statsLast = null;
  statsBox.hidden = true;
  if (on) { statsTick(); statsTimer = setInterval(statsTick, 2000); }
}
$('#stats-on').addEventListener('change', (e) => statsOn(e.target.checked));
statsOn(localStorage.getItem('signalhop.stats') === '1');
