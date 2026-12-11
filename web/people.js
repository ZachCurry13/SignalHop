'use strict';
// "Who's in it" (credits.go): the cast of the show on now, and what else each person
// has been in. Pictures load straight from TVmaze or Wikimedia.
const peopleDlg = $('#people');
let peopleCast = null;

function personCard(p, source) {
  const b = el('button', 'person', '');
  b.type = 'button';
  const pic = el('span', 'face', p.image ? '' : (p.name || '?').slice(0, 1));
  if (p.image) { const img = document.createElement('img'); img.src = p.image; img.alt = ''; img.loading = 'lazy'; img.referrerPolicy = 'no-referrer'; pic.append(img); }
  const txt = el('span', '', '');
  txt.append(el('b', '', p.name), el('small', '', [p.role, p.guest ? 'guest star' : ''].filter(Boolean).join(' · ')));
  b.append(pic, txt);
  b.addEventListener('click', () => showPerson(p, source));
  return b;
}

function showCastList() {
  const c = peopleCast;
  $('#people-back').hidden = true;
  $('#people-title').textContent = c.title;
  $('#people-note').textContent = '';
  $('#people-list').className = 'people-list';
  $('#people-list').replaceChildren(...c.cast.map((p) => personCard(p, c.source)));
  $('#people-src').textContent = 'From ' + (c.source === 'tvmaze' ? 'TVmaze' : 'Wikidata') + '. It can be wrong when another show or movie has the same name.';
}

async function showPerson(p, source) {
  $('#people-back').hidden = false;
  $('#people-title').textContent = p.name;
  $('#people-list').replaceChildren();
  $('#people-note').textContent = 'Looking up…';
  try {
    const list = await api(`/api/cast/person?source=${source}&id=${encodeURIComponent(p.id)}`);
    $('#people-note').textContent = list.length ? 'Also in:' : 'Nothing else is listed.';
    $('#people-list').className = 'people-credits';
    $('#people-list').replaceChildren(...list.map((c) => el('div', '', c.title + (c.year ? ` (${c.year})` : ''))));
  } catch (e) { $('#people-note').textContent = e.message; }
}

async function openPeople() {
  peopleCast = null;
  $('#people-title').textContent = "Who's in it";
  $('#people-back').hidden = true;
  $('#people-list').replaceChildren();
  $('#people-src').textContent = '';
  $('#people-note').textContent = 'Looking up the cast…';
  peopleDlg.showModal();
  try {
    peopleCast = await api('/api/cast?channel=' + encodeURIComponent(current));
    showCastList();
  } catch (e) { $('#people-note').textContent = e.message + '. Live sports, news and local shows usually have no cast list.'; }
}

$('#people-btn').addEventListener('click', openPeople);
$('#people-back').addEventListener('click', showCastList);
$('#people-done').addEventListener('click', () => peopleDlg.close());
// The button shows for live TV; recordings and the Antenna screen have none.
setInterval(() => { $('#people-btn').hidden = !(session && current); }, 1000);
