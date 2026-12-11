'use strict';
// Signal history (signal_history.go): a bar per day of this channel's average quality
// while it was watched or recorded, to spot one getting worse.
async function showSignalHistory(num) {
  let days = [];
  try { days = await api('/api/signal/history?channel=' + encodeURIComponent(num)); } catch { /* none */ }
  $('#sig-hist').hidden = !days.length;
  if (!days.length) return;
  $('#sig-bars').replaceChildren(...days.map((d) => {
    const b = el('i', signalLevel(d.quality));
    b.style.height = Math.max(4, d.quality) + '%';
    b.title = `${d.day}: quality ${d.quality}% (lowest ${d.low}%), strength ${d.strength}%`;
    return b;
  }));
  const avg = (list) => Math.round(list.reduce((s, d) => s + d.quality, 0) / list.length);
  const recent = days.slice(-7), before = days.slice(0, -7);
  let note = `${days.length} day${days.length > 1 ? 's' : ''} of history. Last week's quality: ${avg(recent)}%`;
  if (before.length) {
    const drop = avg(before) - avg(recent);
    note += drop >= 10 ? `, down from ${avg(before)}% before: check the antenna and its cable.` : `; before that ${avg(before)}%.`;
  }
  $('#sig-hist-note').textContent = note;
}
