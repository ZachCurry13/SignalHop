'use strict';
// Player controls: captions, audio tracks, full screen, keyboard keys and swipes.
let ccOn = localStorage.getItem('signalhop.cc') === '1';

function captionTrack() {
  return [...video.textTracks].find((t) => t.kind === 'captions' || t.kind === 'subtitles');
}

function applyCaptions() {
  const cc = captionTrack();
  for (const t of video.textTracks) t.mode = ccOn && t === cc ? 'showing' : 'hidden';
  const btn = $('#cc-btn');
  // broadcast captions, a recording's caption file, or AI captions of live TV (livecc.js)
  btn.hidden = !cc && !(typeof recCues !== 'undefined' && tv.rec && recCues.length) && !(typeof liveCC === 'function' && liveCC());
  btn.setAttribute('aria-pressed', ccOn ? 'true' : 'false');
}
video.textTracks.addEventListener('addtrack', applyCaptions);

function toggleCaptions() {
  ccOn = !ccOn;
  localStorage.setItem('signalhop.cc', ccOn ? '1' : '0');
  applyCaptions();
}

// renderControls shows the audio button when the channel has more than one track.
function renderControls() {
  const btn = $('#audio-btn');
  btn.hidden = tracks.length < 2;
  const t = tracks.find((x) => x.index === audio);
  btn.textContent = 'Audio: ' + (t ? t.label : 'Track ' + (audio + 1));
  $('#audio-menu').replaceChildren(...tracks.map((x) => {
    const item = document.createElement('button');
    item.type = 'button';
    item.setAttribute('role', 'menuitemradio');
    item.setAttribute('aria-checked', x.index === audio ? 'true' : 'false');
    item.textContent = x.label;
    item.addEventListener('click', () => {
      closeAudioMenu();
      if (x.index !== audio) play(current, x.index);
    });
    return item;
  }));
  applyCaptions();
  renderPrev();
  renderRecordButton();
}

function closeAudioMenu() {
  $('#audio-menu').hidden = true;
  $('#audio-btn').setAttribute('aria-expanded', 'false');
}

$('#audio-btn').addEventListener('click', () => {
  const menu = $('#audio-menu');
  menu.hidden = !menu.hidden;
  $('#audio-btn').setAttribute('aria-expanded', menu.hidden ? 'false' : 'true');
});
$('#cc-btn').addEventListener('click', toggleCaptions);

function fullScreen() {
  if (document.fullscreenElement) document.exitFullscreen();
  else if ($('#stage').requestFullscreen) $('#stage').requestFullscreen();
  else if (video.webkitEnterFullscreen) video.webkitEnterFullscreen(); // iPhone
}
$('#full-btn').addEventListener('click', fullScreen);

// Type a channel number (e.g. 5 . 1) to jump to it; Enter jumps at once.
let jumpBuf = '';
let jumpTimer = null;
function jumpKey(k) {
  jumpBuf = k === 'Backspace' ? jumpBuf.slice(0, -1) : (jumpBuf + k).slice(0, 9);
  $('#jump').hidden = !jumpBuf;
  $('#jump').textContent = jumpBuf;
  clearTimeout(jumpTimer);
  if (jumpBuf) jumpTimer = setTimeout(jumpNow, 1500);
}
function jumpNow() {
  clearTimeout(jumpTimer);
  const want = jumpBuf;
  jumpBuf = '';
  const c = channels.find((x) => x.GuideNumber === want) || channels.find((x) => x.GuideNumber === want + '.1')
    || channels.find((x) => x.GuideNumber.startsWith(want));
  if (c) {
    $('#jump').hidden = true;
    play(c.GuideNumber);
  } else {
    $('#jump').textContent = 'No ' + want;
    setTimeout(() => { $('#jump').hidden = true; }, 1200);
  }
}

document.addEventListener('keydown', (e) => {
  if (e.target.closest?.('input, select, textarea') || document.querySelector('dialog[open]') || e.ctrlKey || e.metaKey || e.altKey) return;
  if (/^[0-9.]$/.test(e.key) || (jumpBuf && e.key === 'Backspace')) { e.preventDefault(); jumpKey(e.key); return; }
  if (jumpBuf && e.key === 'Enter') { e.preventDefault(); jumpNow(); return; }
  const actions = {
    Backspace: () => previous && play(previous),
    ArrowUp: () => stepChannel(-1),
    ArrowDown: () => stepChannel(1),
    f: fullScreen,
    c: toggleCaptions,
    m: () => { video.muted = !video.muted; },
    ' ': () => tv.playlist && (video.paused ? video.play() : video.pause()),
    ArrowLeft: () => tv.playlist && seekTo(position() - 10),
    ArrowRight: () => tv.playlist && seekTo(position() + 30),
    g: () => openGuide(),
    r: () => dvr.enabled && openRecordings(),
    '?': () => openHelp(),
  };
  if (e.key === ' ' && e.target.closest?.('button')) return; // Space presses the focused button instead
  if (e.target.closest?.('#rw-track')) return; // the rewind bar handles its own arrow keys
  const act = actions[e.key] || actions[e.key.toLowerCase()];
  if (act) { e.preventDefault(); act(); }
});

// Swipe left or right on the video to change channel.
let touchStart = null;
$('#stage').addEventListener('touchstart', (e) => {
  touchStart = e.touches.length === 1 ? { x: e.touches[0].clientX, y: e.touches[0].clientY } : null;
}, { passive: true });
$('#stage').addEventListener('touchend', (e) => {
  if (!touchStart) return;
  const dx = e.changedTouches[0].clientX - touchStart.x;
  const dy = e.changedTouches[0].clientY - touchStart.y;
  touchStart = null;
  if (Math.abs(dx) > 70 && Math.abs(dy) < 50) stepChannel(dx < 0 ? 1 : -1);
});
