'use strict';
// Score bar over the picture while a game is on (score.go). Shared by the page and the
// TV page, so it is written for old TV browsers (ES5). It asks every 10 seconds, and
// only while a game is on the channel being watched. By default it shows during what
// looks like an ad break (breaks.go, a guess) and for 10 s after a tap or Info.
var SCORE_WORDS = ['college football', 'nfl', 'wnba', 'college basketball', 'nba', 'nhl', 'mlb'];
var scoreTimer = null, scoreFor = '', scoreLast = null, scoreUntil = 0, scoreMode = '';

function isGame(title) {
  title = (title || '').toLowerCase();
  for (var i = 0; i < SCORE_WORDS.length; i++) if (title.indexOf(SCORE_WORDS[i]) >= 0) return true;
  return false;
}

function scoreDraw() {
  var box = document.getElementById('score'), s = scoreLast;
  if (!scoreFor || !s) { box.hidden = true; return; }
  box.textContent = s.away.team + ' ' + s.away.score + '   ' + s.home.team + ' ' + s.home.score + '  ·  ' + (s.state === 'pre' ? 'not started yet' : s.clock);
  box.hidden = !(scoreMode === 'always' || s['break'] || new Date().getTime() < scoreUntil);
}

// scoreShowNow shows the bar for 10 seconds (a tap on the picture, or Info on the TV).
function scoreShowNow() {
  if (!scoreFor) return;
  scoreUntil = new Date().getTime() + 10000;
  scoreDraw();
  setTimeout(scoreDraw, 10100);
}

// scoreWatch follows the channel whose show on now is a game. mode: '' (breaks and
// taps), 'always' or 'off' (display.go).
function scoreWatch(channel, title, mode) {
  var want = mode !== 'off' && channel && isGame(title) ? channel : '';
  scoreMode = mode || '';
  if (want === scoreFor) { scoreDraw(); return; }
  scoreFor = want;
  scoreLast = null;
  clearInterval(scoreTimer);
  scoreDraw();
  if (!want) return;
  var tick = function () {
    api('/api/score?channel=' + encodeURIComponent(want)).then(function (s) {
      if (scoreFor !== want) return;
      scoreLast = s;
      scoreDraw();
    }).catch(function () { if (scoreFor === want) { scoreLast = null; scoreDraw(); } });
  };
  tick();
  scoreTimer = setInterval(tick, 10000);
}
