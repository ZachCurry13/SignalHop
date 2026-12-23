'use strict';
// Recordings grouped by series, with the guide's picture as a poster, a dot on
// unwatched ones, and a "Continue watching" row for recordings stopped part way.

const isClip = (j) => (j.file || '').startsWith('Clips/');
function seriesKey(j) { return (isClip(j) ? 'clip:' : '') + (j.seriesId || 't:' + j.title.toLowerCase()); }
const unwatched = (j) => j.status === 'done' && !j.watched && !(pos(j) > 30);
const partWatched = (j) => j.status === 'done' && !j.watched && pos(j) > 30;

// groupRecordings turns recordings (newest first) into rows: Continue watching, then
// one folding group per series with more than one recording, one-offs as they are.
function groupRecordings(done, row) {
  const out = [];
  const cont = done.filter(partWatched).slice(0, 6);
  if (cont.length) {
    const strip = el('div', 'cont-strip');
    strip.append(...cont.map((j) => {
      const b = el('button', 'poster');
      b.type = 'button';
      if (j.image) b.append(pic(j.image, 'show-pic'));
      b.append(el('span', 'p-title', j.title), Object.assign(el('span', 'prog'), {}));
      const fill = el('i');
      fill.style.width = Math.min(100, (pos(j) / (j.length || 1)) * 100) + '%';
      b.lastChild.append(fill);
      b.addEventListener('click', () => playRecording(j, Math.max(0, pos(j) - 5)));
      return b;
    }));
    out.push(el('p', 'group', 'Continue watching'), strip);
  }
  const groups = new Map();
  for (const j of done) {
    const k = seriesKey(j);
    if (!groups.has(k)) groups.set(k, []);
    groups.get(k).push(j);
  }
  for (const list of groups.values()) {
    if (list.length === 1) { out.push(withPoster(row(list[0]), list[0])); continue; }
    const box = el('details', 'series');
    box.dataset.key = seriesKey(list[0]);
    const sum = el('summary');
    const img = (list.find((j) => j.image) || {}).image;
    if (img) sum.append(pic(img, 'show-pic'));
    const n = list.filter(unwatched).length;
    const name = el('b', null, list[0].title);
    if (n) name.prepend(el('span', 'unseen-dot'));
    const text = el('div');
    text.append(name, el('div', 'hint', (isClip(list[0]) ? `✂ ${list.length} clips` : `${list.length} recordings`) + (n ? ` · ${n} unwatched` : '')));
    sum.append(text);
    box.append(sum, ...list.map((j) => withPoster(row(j), j)));
    out.push(box);
  }
  return out;
}

function withPoster(r, j) {
  if (j.image) r.prepend(pic(j.image, 'show-pic'));
  if (unwatched(j)) r.querySelector('.sub').previousSibling.prepend(el('span', 'unseen-dot'));
  return r;
}
