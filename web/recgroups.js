'use strict';
// Recordings grouped by series, with the guide's picture as a poster, a dot on
// unwatched ones, and a "Continue watching" row for recordings stopped part way.

function seriesKey(j) { return j.seriesId || 't:' + j.title.toLowerCase(); }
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
    const sum = el('summary');
    const img = (list.find((j) => j.image) || {}).image;
    if (img) sum.append(pic(img, 'show-pic'));
    const n = list.filter(unwatched).length;
    sum.append(el('b', null, list[0].title), el('span', 'hint', ` · ${list.length} recordings` + (n ? ` · ${n} unwatched` : '')));
    if (n) sum.append(el('span', 'unseen-dot'));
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

// downloadMenu offers the recording as is, or a smaller copy for a phone (dvr_download.go).
function downloadMenu(j) {
  const sel = el('select', 'icon-btn');
  sel.setAttribute('aria-label', 'Download ' + j.title);
  sel.append(new Option('Download…', ''), new Option('Full size' + (j.size ? ' (' + gb(j.size) + ')' : ''), 'full'), new Option('Smaller, for a phone', 'small'));
  sel.addEventListener('change', () => {
    if (!sel.value) return;
    const a = el('a');
    a.href = `/api/dvr/jobs/${j.id}/download` + (sel.value === 'small' ? '?size=small' : '');
    a.download = '';
    document.body.append(a);
    a.click();
    a.remove();
    if (sel.value === 'small') toast('rec', 'The smaller copy is made while it downloads, so it takes a while.', 'info');
    sel.value = '';
  });
  return sel;
}
