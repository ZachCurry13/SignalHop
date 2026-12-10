'use strict';
// AI on this NAS: settings (Tuner panel), asking the Guide in plain words, and tonight's picks.
let aiState = {};
let aiPoll = 0;

function showAI(v) {
  aiState = v;
  $('#ai-guide').checked = !!v.guide;
  $('#ai-captions').checked = !!v.captions;
  if (document.activeElement !== $('#ai-ollama')) $('#ai-ollama').value = v.ollama || '';
  if (document.activeElement !== $('#ai-whisper')) $('#ai-whisper').value = v.whisper || '';
  $('#ai-note').textContent = v.picking ? (v.note || 'Testing the models…')
    : v.guide ? (v.model ? `Using ${v.model}. ` : 'No model picked yet. ') + (v.note && !v.note.startsWith('Picked') ? v.note : '') : '';
  clearTimeout(aiPoll);
  if (v.picking) aiPoll = setTimeout(() => api('/api/ai').then(showAI).catch(() => {}), 3000);
}
async function saveAI() {
  const body = { guide: $('#ai-guide').checked, ollama: $('#ai-ollama').value.trim(), captions: $('#ai-captions').checked, whisper: $('#ai-whisper').value.trim() };
  $('#ai-note').textContent = body.guide && !body.ollama ? 'Looking for Ollama…' : 'Saving…';
  try { showAI(await postJSON('/api/ai', body)); } catch (e) { $('#ai-note').textContent = e.message; api('/api/ai').then((v) => { aiState = v; }).catch(() => {}); }
}
for (const id of ['#ai-guide', '#ai-captions', '#ai-ollama', '#ai-whisper']) $(id).addEventListener('change', saveAI);
$('#ai-pick').addEventListener('click', async () => {
  try { showAI(await postJSON('/api/ai/pick', {})); } catch (e) { $('#ai-note').textContent = e.message; }
});
$('#ai-wtest').addEventListener('click', async () => {
  $('#ai-note').textContent = 'Asking the Whisper server…';
  try {
    const r = await postJSON('/api/ai/whisper/test', {});
    $('#ai-note').textContent = `The Whisper server answered in ${r.seconds.toFixed(1)} s.`;
  } catch (e) { $('#ai-note').textContent = e.message; }
});
$('#tuner-btn').addEventListener('click', () => api('/api/ai').then(showAI).catch(() => {}));

// --- asking the Guide ---
const smart = () => aiState.guide && aiState.model;
function filterText(f) {
  const parts = [];
  if (f.words && f.words.length) parts.push(f.words.join(', '));
  if (f.kinds && f.kinds.length) parts.push(f.kinds.join(' or '));
  if (f.days && f.days.length) parts.push(f.days.map((d) => (d === 0 ? 'today' : d === 1 ? 'tomorrow' : new Date(Date.now() + d * 864e5).toLocaleDateString([], { weekday: 'long' }))).join(', '));
  if (f.toHour) parts.push(`${f.fromHour}:00–${f.toHour}:00`);
  return parts.join(' · ');
}
async function askGuide() {
  const q = searchBox.value.trim();
  const token = ++searchToken;
  $('#ask-btn').hidden = true;
  $('#guide-grid').hidden = true;
  $('#search-note').hidden = false;
  $('#search-results').hidden = false;
  $('#search-note').textContent = '✨ Asking…';
  try {
    const [r] = await Promise.all([api('/api/ai/ask?q=' + encodeURIComponent(q)), loadDVR()]);
    if (token !== searchToken) return;
    $('#search-note').textContent = `✨ Searched for: ${filterText(r.filters)}` + (r.found.length ? '' : ' · nothing found in the next two days');
    $('#search-results').replaceChildren(...r.found.map(foundCard));
  } catch (e) {
    if (token === searchToken) $('#search-note').textContent = e.message;
  }
}
searchBox.addEventListener('input', () => {
  const q = searchBox.value.trim();
  $('#ask-btn').hidden = !smart() || q.split(/\s+/).length < 2;
  $('#ask-btn').textContent = `✨ Ask: “${q}”`;
});
searchBox.addEventListener('keydown', (e) => { if (e.key === 'Enter' && smart() && searchBox.value.trim().length >= 3) { e.preventDefault(); askGuide(); } });
$('#ask-btn').addEventListener('click', askGuide);

// Tonight: three picks from the favorite channels (or the first ones), made once an hour.
function tonightChannels() {
  const favs = JSON.parse(localStorage.getItem('signalhop.favs') || '[]');
  return (favs.length ? favs : channels.slice(0, 15).map((c) => c.GuideNumber)).slice(0, 30);
}
async function showTonight() {
  const p = $('#ai-tonight');
  if (!smart()) { p.hidden = true; return; }
  try {
    const r = await api('/api/ai/tonight?ch=' + encodeURIComponent(tonightChannels().join(',')));
    p.hidden = !r.picks || !r.picks.length;
    if (!p.hidden) p.textContent = '✨ Tonight: ' + r.picks.map((x) => `${x.title} (${chName(x.channel)}, ${clock(x.start)}, ${x.why.toLowerCase()})`).join(' · ');
  } catch { p.hidden = true; }
}
$('#guide-btn').addEventListener('click', showTonight);
api('/api/ai').then((v) => { aiState = v; }).catch(() => {});
