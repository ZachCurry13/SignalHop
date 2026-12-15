'use strict';
// The buttons and rewind bar over the picture fade out after a few seconds of playing,
// and come back on a tap, a mouse move or a key. They stay while paused, while a menu
// from them is open, and while a mouse pointer is on them. Skip ad always stays.
const stage = $('#stage');
let idleTimer = 0;

// Phones keep :hover on the last spot touched, so "the pointer is on them" counts only
// with a real mouse; otherwise a tap near the buttons would keep them up for good.
const mouse = matchMedia('(hover: hover) and (pointer: fine)');
function busy() {
  return video.paused || !!stage.querySelector('.menu:not([hidden]), .clipbar:not([hidden])') ||
    (mouse.matches && !!stage.querySelector('.controls:hover, .rewind:hover'));
}
function wake() {
  stage.classList.remove('idle');
  clearTimeout(idleTimer);
  idleTimer = setTimeout(function sleep() {
    if (busy()) { idleTimer = setTimeout(sleep, 2000); return; }
    stage.classList.add('idle');
  }, 4000);
}
// A tap on a faded picture only brings the buttons back; it does not also press one.
let revealing = false;
stage.addEventListener('pointerdown', () => { revealing = stage.classList.contains('idle'); wake(); scoreShowNow(); }, true);
stage.addEventListener('click', (e) => {
  if (revealing) { e.stopPropagation(); e.preventDefault(); revealing = false; }
}, true);
stage.addEventListener('pointermove', (e) => { if (e.pointerType === 'mouse') wake(); });
document.addEventListener('keydown', wake);
for (const ev of ['pause', 'play', 'playing']) video.addEventListener(ev, wake);
wake();
