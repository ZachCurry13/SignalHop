// LG launcher: opens SignalHop's TV page at once. Old-browser JavaScript only (webOS 4 has Chrome 53).
// The address comes from, in order: address.txt (written by the setup command over SSH), the
// one saved here before, a search of the home network on SignalHop's usual port, or the form.
// Launching with {"setup": true} shows the form, to change the address.
var addr = document.getElementById('addr'), msg = document.getElementById('msg');
var PORT = 8080; // SignalHop's default; other ports are set with the form or the setup command
var APP_VERSION = '@APP_VERSION@'; // filled in by build-ipk.sh

function $(id) { return document.getElementById(id); }
function clean(s) {
  s = (s || '').replace(/\s+/g, '').replace(/\/+$/, '');
  if (s && !/^https?:\/\//i.test(s)) s = 'http://' + s;
  return /^https?:\/\/[A-Za-z0-9.\-\[\]:]+$/.test(s) ? s : '';
}
function say(text) { $('setup').hidden = true; $('wait').hidden = false; $('waitText').textContent = text; }
function setup(text) {
  $('wait').hidden = true;
  $('setup').hidden = false;
  addr.value = localStorage.getItem('signalhop.addr') || '';
  msg.textContent = text || '';
  addr.focus();
}
// check calls back with true when SignalHop answers at base.
function check(base, wait, done) {
  var x = new XMLHttpRequest(), called = false;
  function once(ok) { if (!called) { called = true; done(ok); } }
  x.timeout = wait;
  x.onload = function () { once(x.status === 200 && x.responseText === 'ok'); };
  x.onerror = x.ontimeout = function () { once(false); };
  x.open('GET', base + '/healthz');
  x.send();
}
function open(base, onFail) {
  say('Opening SignalHop…');
  check(base, 6000, function (ok) {
    if (!ok) { onFail(); return; }
    localStorage.setItem('signalhop.addr', base);
    location.replace(base + '/tv?app=' + APP_VERSION);
  });
}

// --- searching the home network: the TV's own address, then every neighbor on PORT ---
function myAddress(done) {
  var PC = window.RTCPeerConnection || window.webkitRTCPeerConnection, found = false;
  if (!PC) { done(''); return; }
  var pc = new PC({ iceServers: [] });
  pc.createDataChannel('x');
  pc.onicecandidate = function (e) {
    var m = e.candidate && /(\d+\.\d+\.\d+)\.\d+/.exec(e.candidate.candidate);
    if (m && !found && !/^(127|169\.254)\./.test(m[1])) { found = true; pc.close(); done(m[1]); }
  };
  pc.createOffer().then(function (o) { return pc.setLocalDescription(o); });
  setTimeout(function () { if (!found) { found = true; done(''); } }, 2000);
}
function search() {
  say('Looking for SignalHop on your home network…');
  myAddress(function (net) {
    if (!net) { setup('SignalHop was not found by itself. Enter its address.'); return; }
    var next = 1, busy = 0, hit = '';
    function more() {
      while (!hit && busy < 24 && next < 255) {
        var base = 'http://' + net + '.' + next++ + ':' + PORT;
        busy++;
        check(base, 1500, (function (b) { return function (ok) {
          busy--;
          if (ok && !hit) { hit = b; open(b, function () { setup(); }); return; }
          if (!hit && busy === 0 && next >= 255) setup('SignalHop was not found on port ' + PORT + '. Enter its address.');
          else more();
        }; })(base));
      }
    }
    more();
  });
}

$('go').addEventListener('click', function () {
  var base = clean(addr.value);
  if (!base) { msg.textContent = 'That does not look like an address, for example http://192.168.1.20:8080'; return; }
  open(base, function () { setup('No answer from SignalHop at ' + base + '. Check the address and that SignalHop is running.'); });
});
addr.addEventListener('keydown', function (e) { if (e.keyCode === 13) $('go').click(); });
document.addEventListener('keydown', function (e) { // Down from the box reaches the button on a remote
  if (e.keyCode === 40) $('go').focus();
  if (e.keyCode === 38) addr.focus();
});

function start(fromFile) {
  var params = {};
  try { params = JSON.parse((window.PalmSystem && PalmSystem.launchParams) || '{}') || {}; } catch (e) {}
  if (params.setup) { setup(); return; }
  var saved = clean(fromFile) || localStorage.getItem('signalhop.addr');
  if (saved) open(saved, function () { setup('No answer from SignalHop at ' + saved + '. Is it running? Check the address.'); });
  else search();
}
// address.txt sits beside this page when the setup command wrote one.
(function () {
  var x = new XMLHttpRequest();
  x.onload = x.onerror = function () { start(x.status === 200 || x.status === 0 ? x.responseText : ''); };
  try { x.open('GET', 'address.txt'); x.send(); } catch (e) { start(''); }
})();
