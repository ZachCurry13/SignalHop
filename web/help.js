'use strict';
// Help guide (top right, or the ? key) and the welcome tour shown on a browser's first visit.
const helpDlg = $('#help');
const tourDlg = $('#tour');
let tourStep = 0;

function buildHelp() {
  $('#help-list').replaceChildren(...HELP.map(([title, body], i) => {
    const d = document.createElement('details');
    d.open = i === 0; // quick keys open
    const s = document.createElement('summary');
    s.textContent = title;
    const div = document.createElement('div');
    div.innerHTML = body; // fixed text from helptext.js, never from outside
    d.append(s, div);
    return d;
  }));
}

function filterHelp() {
  const q = $('#help-search').value.trim().toLowerCase();
  let any = false;
  for (const d of $('#help-list').children) {
    const hit = !q || d.textContent.toLowerCase().includes(q);
    d.hidden = !hit;
    if (q) d.open = hit;
    any = any || hit;
  }
  $('#help-none').hidden = any;
}

function openHelp() {
  if (helpDlg.open) return;
  $('#help-search').value = '';
  buildHelp();
  filterHelp();
  helpDlg.showModal();
}

function showTourStep() {
  const [title, body] = TOUR[tourStep];
  $('#tour-title').textContent = title;
  $('#tour-body').innerHTML = body; // fixed text from helptext.js
  $('#tour-dots').replaceChildren(...TOUR.map((_, i) => { const d = document.createElement('i'); if (i === tourStep) d.className = 'on'; return d; }));
  $('#tour-back').hidden = tourStep === 0;
  $('#tour-next').textContent = tourStep === TOUR.length - 1 ? 'Done' : 'Next';
}

function openTour() {
  tourStep = 0;
  showTourStep();
  if (!tourDlg.open) tourDlg.showModal();
  $('#tour-next').focus();
}

tourDlg.addEventListener('close', () => localStorage.setItem('signalhop.toured', '1')); // Skip, Done or Esc: once per browser
$('#tour-next').addEventListener('click', () => {
  if (tourStep === TOUR.length - 1) { tourDlg.close(); return; }
  tourStep++;
  showTourStep();
});
$('#tour-back').addEventListener('click', () => { tourStep = Math.max(0, tourStep - 1); showTourStep(); });
$('#tour-skip').addEventListener('click', () => tourDlg.close());
$('#help-btn').addEventListener('click', openHelp);
$('#help-done').addEventListener('click', () => helpDlg.close());
$('#help-search').addEventListener('input', filterHelp);
$('#help-tv').addEventListener('click', () => { localStorage.setItem('signalhop.tv', '1'); location.href = '/tv'; });
$('#help-tour').addEventListener('click', () => { helpDlg.close(); openTour(); });

if (!localStorage.getItem('signalhop.toured')) openTour();
