'use strict';
// Text size for this device, and the household's TV text size and caption look
// (display.go). The classes on <html> are styled in style.css and tv.css.
function applyDisplay(d, text) {
  window.scoreOff = d.score === 'off';
  const html = document.documentElement;
  html.classList.toggle('text-large', text === 'large');
  html.classList.toggle('cc-large', d.ccSize === 'large');
  html.classList.toggle('cc-xl', d.ccSize === 'xl');
  html.classList.toggle('cc-clear', d.ccBack === 'clear');
}
let display = {};
const textSize = () => localStorage.getItem('signalhop.text') || '';
api('/api/display').then((d) => {
  display = d || {};
  $('#tv-text').value = display.tvText || '';
  $('#cc-size').value = display.ccSize || '';
  $('#cc-back').value = display.ccBack || '';
  $('#score-on').value = display.score || '';
  $('#warm-next').checked = !!display.warmNext;
  applyDisplay(display, textSize());
}).catch(() => applyDisplay({}, textSize()));
$('#text-size').value = textSize();
$('#text-size').addEventListener('change', (e) => { localStorage.setItem('signalhop.text', e.target.value); applyDisplay(display, e.target.value); });
for (const id of ['#tv-text', '#cc-size', '#cc-back', '#score-on', '#warm-next']) {
  $(id).addEventListener('change', async () => {
    const body = { tvText: $('#tv-text').value, ccSize: $('#cc-size').value, ccBack: $('#cc-back').value, score: $('#score-on').value, warmNext: $('#warm-next').checked };
    try { display = await postJSON('/api/display', body); applyDisplay(display, textSize()); } catch (e) { $('#hw-note').textContent = e.message; }
  });
}
