'use strict';
// TV remote mode: what each remote button does. webOS key codes, plus a keyboard's for testing.
// Help shows the code of the last button pressed, so an unknown remote can be checked quickly.
var KEY = { 37: 'left', 38: 'up', 39: 'right', 40: 'down', 13: 'ok', 461: 'back', 8: 'back', 27: 'back',
  33: 'chup', 427: 'chup', 34: 'chdown', 428: 'chdown',
  415: 'play', 19: 'pause', 179: 'toggle', 10252: 'toggle', 32: 'toggle', 413: 'stop', 412: 'rew', 417: 'ff', 416: 'rec',
  // LG: FAV is 1011; GUIDE and LIST never reach apps
  457: 'info', 458: 'guide', 1011: 'fav', 65: 'ask', 460: 'cc', 403: 'red', 404: 'green', 405: 'yellow', 406: 'blue',
  71: 'guide', 73: 'info', 76: 'list', 70: 'fav', 82: 'rec', 67: 'cc', 72: 'blue', 83: 'stop' };
var digits = '', digitTimer = null;

function typeDigit(ch) {
  digits += ch;
  toast('Channel ' + digits, true);
  clearTimeout(digitTimer);
  digitTimer = setTimeout(tuneDigits, 1500);
}
function pinKey(d, k) { // a locked channel's PIN, typed with the number buttons
  if (d >= 0) { pin += d; toast('PIN ' + new Array(pin.length + 1).join('•'), true); return; }
  var retry = pinFor;
  pinFor = null;
  if (k === 'ok') retry(); else { pin = ''; toast(''); }
}
function tuneDigits() { clearTimeout(digitTimer); var n = digits; digits = ''; if (n) play(n); }

// Buttons that work the same whatever is open: playing, and the shortcuts to each screen.
function anywhere(k) {
  if (k === 'play' || k === 'pause' || k === 'toggle') togglePause(k === 'toggle' ? '' : k);
  else if (k === 'rew') skip(-10);
  else if (k === 'ff') skip(30);
  else if (k === 'stop') toLive();
  else if (k === 'cc') captions();
  else if (k === 'guide' || k === 'green') { closeSide(); openGuide(); }
  else if (k === 'red') { closeGuide(); openSide('recordings'); }
  else if (k === 'list' || k === 'yellow') { closeGuide(); openSide('channels'); }
  else if (k === 'fav') { closeGuide(); toggleFav(); }
  else if (k === 'blue') $('help').hidden = false;
  else if (k === 'ask') openAsk();
  else return false;
  return true;
}

function watchKey(k) {
  if (k === 'ok' && skipMark()) return;
  if (k === 'ok' || k === 'up' || k === 'down') openSide('channels');
  else if (k === 'chup') step(1);
  else if (k === 'chdown') step(-1);
  else if (k === 'info') { banner($('banner').hidden); scoreShowNow(); }
  else if (k === 'rec' && current) { var p = (guide[current] || [])[0]; record(current, 0, p ? p.title : 'This show'); }
  else if (k === 'back') { banner(false); toast(''); }
}

document.addEventListener('keydown', function (e) {
  var code = e.keyCode, k = KEY[code];
  $('keycode').textContent = code + (k ? ' (' + k + ')' : '');
  var d = code >= 48 && code <= 57 ? code - 48 : code >= 96 && code <= 105 ? code - 96 : -1;
  if (!$('ask').hidden) return; // typing in the Ask box; its own keys handle OK and Back
  if (pinFor && (d >= 0 || k === 'ok' || k === 'back')) { pinKey(d, k); e.preventDefault(); return; }
  if (d >= 0 && $('menu').hidden) { typeDigit(String(d)); e.preventDefault(); return; }
  if ((code === 190 || code === 110 || code === 189 || code === 109) && digits) { typeDigit('.'); e.preventDefault(); return; }
  if (!k) return;
  e.preventDefault();
  if (k === 'ok' && digits) { tuneDigits(); return; }
  if (!$('menu').hidden) { menuKey(k); return; }
  if (!$('help').hidden) {
    if (k === 'back' || k === 'ok' || k === 'blue') { $('help').scrollTop = 0; $('help').hidden = true; }
    if (k === 'up' || k === 'down') $('help').scrollTop += k === 'up' ? -200 : 200; // a smaller screen does not fit it all
    return;
  }
  if (!$('grid').hidden) { if (k === 'guide' || k === 'green') closeGuide(); else if (k === 'rec' || !anywhere(k)) gridKey(k); return; }
  if (anywhere(k)) return;
  if (!$('side').hidden) sideKey(k); else watchKey(k);
});

boot();
