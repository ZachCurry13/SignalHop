'use strict';
// Score bar over the picture while a game is on (score.go). Shared by the page and the
// TV page, so it is written for old TV browsers (ES5). It asks every 30 seconds, and
// only while a game is on the channel being watched.
var SCORE_WORDS = ['college football', 'nfl', 'wnba', 'college basketball', 'nba', 'nhl', 'mlb'];
var scoreTimer = null, scoreFor = '';

function isGame(title) {
  title = (title || '').toLowerCase();
  for (var i = 0; i < SCORE_WORDS.length; i++) if (title.indexOf(SCORE_WORDS[i]) >= 0) return true;
  return false;
}

// scoreWatch shows the bar for a channel whose show on now is a game; off hides it.
function scoreWatch(channel, title, off) {
  var box = document.getElementById('score');
  var want = !off && channel && isGame(title) ? channel : '';
  if (want === scoreFor) return;
  scoreFor = want;
  clearInterval(scoreTimer);
  box.hidden = true;
  if (!want) return;
  var tick = function () {
    api('/api/score?channel=' + encodeURIComponent(want)).then(function (s) {
      if (scoreFor !== want) return;
      box.textContent = s.away.team + ' ' + s.away.score + '   ' + s.home.team + ' ' + s.home.score + '  ·  ' + s.clock;
      box.hidden = false;
    }).catch(function () { if (scoreFor === want) box.hidden = true; });
  };
  tick();
  scoreTimer = setInterval(tick, 30000);
}
