'use strict';
// Reminders (reminders.go): shared by the page and the TV page, so written in ES5.
// Every minute, a show with a reminder that starts within 10 minutes is announced once
// on this device; notify(text, channel) is each page's own way to show it.
var reminders = [];
function loadReminders() {
  return api('/api/reminders').then(function (r) { reminders = r || []; return reminders; }).catch(function () { return reminders; });
}
function hasReminder(channel, start) {
  for (var i = 0; i < reminders.length; i++) if (reminders[i].channel === channel && reminders[i].start === start) return true;
  return false;
}
function checkReminders(notify) {
  loadReminders().then(function (list) {
    var now = Date.now() / 1000;
    var seen = JSON.parse(localStorage.getItem('signalhop.reminded') || '[]');
    for (var i = 0; i < list.length; i++) {
      var r = list[i], key = r.channel + '@' + r.start;
      if (r.start - now > 600 || seen.indexOf(key) >= 0) continue;
      seen.push(key);
      var mins = Math.round((r.start - now) / 60);
      notify(r.title + (mins > 0 ? ' starts in ' + mins + ' min' : ' has started') + ' on ' + r.channel, r.channel);
    }
    localStorage.setItem('signalhop.reminded', JSON.stringify(seen.slice(-100)));
  });
}
