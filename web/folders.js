'use strict';
// Recordings → Rules and settings → Library folders: browse the recordings folder
// and pick where TV shows and movies go.

const lib = { tv: '.', movies: 'Movies', pick: '', at: '.' };
const shown = (p) => (p === '.' || p === '' ? '/' : '/' + p);

function showFolders(s) {
  lib.tv = s.tvFolder || '.';
  lib.movies = s.movieFolder || 'Movies';
  $('#lf-tv').textContent = shown(lib.tv);
  $('#lf-movies').textContent = shown(lib.movies);
}

async function browse(path) {
  state('#lf-state', 'Reading folders…');
  try {
    const r = await api('/api/dvr/folders?path=' + encodeURIComponent(path));
    lib.at = r.path;
    $('#lf-path').textContent = shown(r.path);
    $('#lf-list').replaceChildren(...r.folders.map((f) => {
      const b = document.createElement('button');
      b.type = 'button';
      b.className = 'folder';
      b.textContent = `📁 ${f.name} · ${f.videos}${f.more ? '+' : ''} video${f.videos === 1 ? '' : 's'}`;
      b.addEventListener('click', () => browse(r.path === '.' ? f.name : r.path + '/' + f.name));
      const li = document.createElement('li');
      li.append(b);
      return li;
    }));
    if (!r.folders.length) $('#lf-list').textContent = 'No folders inside.';
    $('#lf-up').disabled = r.path === '.';
    state('#lf-state', '');
  } catch (err) { state('#lf-state', err.message); }
}

document.querySelectorAll('#lib-folders [data-pick]').forEach((b) => b.addEventListener('click', () => {
  lib.pick = b.dataset.pick;
  $('#lf-title').textContent = lib.pick === 'tv' ? 'Choose the TV shows folder:' : 'Choose the movies folder:';
  $('#lf-browse').hidden = false;
  const cur = lib[lib.pick];
  browse(cur.includes('/') ? cur.slice(0, cur.lastIndexOf('/')) : '.');
}));
$('#lf-up').addEventListener('click', () => browse(lib.at.includes('/') ? lib.at.slice(0, lib.at.lastIndexOf('/')) : '.'));
$('#lf-cancel').addEventListener('click', () => { $('#lf-browse').hidden = true; state('#lf-state', ''); });
$('#lf-use').addEventListener('click', async () => {
  const want = { tv: lib.tv, movies: lib.movies, [lib.pick]: lib.at };
  try {
    dvr = await postJSON('/api/dvr/folders', want);
    showFolders(dvr.settings);
    $('#lf-browse').hidden = true;
    state('#lf-state', 'Saved. New recordings go there.');
  } catch (err) { state('#lf-state', err.message); }
});
