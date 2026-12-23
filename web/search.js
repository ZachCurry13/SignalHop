'use strict';
// Show search in the Guide: finds shows in the next two days (all the free guide covers).
const searchBox = $('#guide-search');
let searchTimer = 0;
let searchToken = 0;
let found = []; // the shows on the cards: what the last search, or ✨ Ask (ai.js), found

function chName(num) { const c = channels.find((x) => x.GuideNumber === num); return c ? `${num} ${c.GuideName}` : num; }

function airDay(unix) {
  const d = new Date(unix * 1000);
  const today = new Date().toDateString();
  const day = d.toDateString() === today ? 'Today' : d.toLocaleDateString([], { weekday: 'short' });
  return `${day} ${clock(unix)}`;
}

function foundCard(f) {
  const card = el('div', 'found');
  const head = el('div', 'found-head');
  const name = el('div');
  name.append(el('b', null, f.title), el('span', 'hint', ` · ${f.movie ? 'movie' : f.seriesId ? 'series' : 'show'} · ${f.airings.length} airing${f.airings.length > 1 ? 's' : ''}`));
  const acts = el('div', 'acts');
  // run does what a button says, then draws the cards again with what is planned now
  const run = (fn) => async () => { try { await fn(); } catch (e) { toast('rec', e.message); } showCards(found); };
  if (dvr.enabled && f.seriesId && !f.movie) {
    for (const [label, newOnly] of [['Series: new', true], ['Series: all', false]]) {
      const b = btn(label, run(async () => {
        dvr = await postJSON('/api/dvr/rules', { kind: 'series', seriesId: f.seriesId, newOnly });
        toast('rec', `${newOnly ? 'New episodes' : 'All episodes'} of ${f.title} will be recorded.`, 'info');
      }));
      b.prepend(el('span', 'rec-dot'));
      acts.append(b);
    }
  }
  head.append(name, acts);
  const img = (f.airings.find((a) => a.image) || {}).image;
  if (img) head.prepend(pic(img, 'show-pic'));
  card.append(head);
  const now = Date.now() / 1000;
  const rows = f.airings.map((a) => {
    const row = el('div', 'air');
    const what = el('span');
    what.append(el('span', 'when', airDay(a.start)), ` · ${chName(a.channel)}`
      + (a.episodeNumber ? ` · ${a.episodeNumber}` : '') + (a.episodeTitle ? ` ${a.episodeTitle}` : ''));
    if (a.first) what.append(el('span', 'new', ' new'));
    const side = el('span', 'acts');
    if (a.start <= now) side.append(btn('▶ Watch', () => { guideDlg.close(); play(a.channel); }));
    const job = planFor(a.channel, a.start);
    if (job) {
      const s = el('span', 'hint', job.status === 'recording' ? 'Recording' : 'Scheduled');
      s.prepend(el('span', 'rec-dot'));
      side.append(s, btn(job.status === 'recording' ? 'Stop' : 'Cancel', run(() => unplan(job))));
    } else if (!dvr.enabled) {
      side.append(el('span', 'hint', 'Recording is off'));
    } else if (dvr.enabled) {
      side.append(btn('Record', run(async () => {
        dvr = await postJSON('/api/dvr/record', { channel: a.channel, start: a.start });
        toast('rec', `${f.title} will be recorded.`, 'info');
      })));
    }
    row.append(what, side);
    return row;
  });
  card.append(...rows.slice(0, f.all ? rows.length : 3));
  if (rows.length > 3 && !f.all) {
    const more = btn(`+ ${rows.length - 3} more`, () => { f.all = true; more.replaceWith(...rows.slice(3)); });
    card.append(more);
  }
  return card;
}

function showCards(shows) {
  found = shows;
  $('#search-results').replaceChildren(...found.map(foundCard));
}

// searchView shows what was found, or the grid.
function searchView(on) {
  for (const id of ['#guide-grid', '#guide-note']) $(id).hidden = on;
  for (const id of ['#search-results', '#search-note']) $(id).hidden = !on;
  for (const b of $('#guide-kinds').children) b.setAttribute('aria-pressed', String(b.dataset.kind === browseKind));
  for (const b of $('#guide-jumps').children) b.setAttribute('aria-pressed', String(!on && Number(b.dataset.from) === guideFrom));
  if (!searchBox.value.trim()) $('#ask-btn').hidden = true;
}

// Browse buttons: the guide's own kinds (guide_search.go), shown like a search.
let browseKind = '';
$('#guide-kinds').replaceChildren(...['Movies', 'Sports', 'News', 'Kids'].map((k) => {
  const b = btn(k, () => { browseKind = browseKind === k ? '' : k; searchBox.value = ''; runSearch(); });
  b.dataset.kind = k;
  return b;
}));

async function runSearch() {
  const q = searchBox.value.trim();
  if (q) browseKind = '';
  const searching = q.length >= 2 || !!browseKind;
  searchView(searching);
  if (!searching) return;
  const token = ++searchToken;
  $('#search-note').textContent = 'Searching…';
  try {
    const query = browseKind ? 'kind=' + browseKind : 'q=' + encodeURIComponent(q);
    const [shows] = await Promise.all([api('/api/guide/search?' + query), loadDVR()]);
    if (token !== searchToken) return;
    showCards(shows);
    $('#search-note').textContent = (found.length
      ? `${browseKind ? `${browseKind}: ${found.length}` : `${found.length === 40 ? 'The first ' : ''}${found.length} show${found.length > 1 ? 's' : ''}`} found in the next two days`
      : 'Nothing found in the next two days. The free guide reaches about two days ahead.')
      + (dvr.enabled ? '' : '. ' + (dvr.off || 'Recording is off.'));
  } catch (e) {
    if (token === searchToken) $('#search-note').textContent = e.message;
  }
}

// endSearch goes back to the grid.
function endSearch() { searchBox.value = ''; browseKind = ''; runSearch(); }
searchBox.addEventListener('input', () => { clearTimeout(searchTimer); searchTimer = setTimeout(runSearch, 300); });
guideDlg.addEventListener('close', endSearch);
