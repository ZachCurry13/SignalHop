'use strict';
// Phones: the bottom bar and More. Each button presses the matching top-bar button,
// which phones hide (phone.css), so every feature keeps one code path.

const press = (id) => $('#' + id).click();
function go(target) {
  document.querySelectorAll('dialog[open]').forEach((d) => d.close());
  if (target === 'watch') { scrollTo({ top: 0, behavior: 'smooth' }); return; }
  if (target === 'more') { $('#more').showModal(); return; }
  if (target === 'rec-rules') { press('rec-btn'); recDlg.querySelector('[data-tab=rules]').click(); return; }
  press(target);
}
document.querySelectorAll('[data-go]').forEach((b) => b.addEventListener('click', () => go(b.dataset.go)));

// A bottom-bar or More button shows only while its top-bar button would.
function mirror() {
  document.querySelectorAll('[data-go]').forEach((b) => {
    const src = document.getElementById(b.dataset.go);
    if (src && src.tagName === 'BUTTON') b.hidden = src.hidden;
  });
}
const watched = ['rec-btn', 'install-btn', 'antenna-btn', 'mv-btn'].map((id) => document.getElementById(id)).filter(Boolean);
const obs = new MutationObserver(mirror);
watched.forEach((e) => obs.observe(e, { attributes: true, attributeFilter: ['hidden'] }));
mirror();
