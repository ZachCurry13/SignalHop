'use strict';
// Profiles (profiles.go): favorites, hidden channels and resume points per person.
// "Just this device" keeps them in this browser, as before.
let profileName = localStorage.getItem('signalhop.profile') || '';
let profiles = {};

// pos is where the person watching stopped in a recording.
function pos(j) { return profileName ? (j.positions || {})[profileName] || 0 : j.position; }

function syncProfile() {
  if (!profileName) return;
  postJSON('/api/profiles', { name: profileName, favs: [...favs], hidden: [...hidden] })
    .then((p) => { profiles = p; }).catch(() => {});
}

function useProfile(name) {
  profileName = name;
  localStorage.setItem('signalhop.profile', name);
  const p = name ? profiles[name] : { favs: JSON.parse(localStorage.getItem('signalhop.favs') || '[]'), hidden: JSON.parse(localStorage.getItem('signalhop.hidden') || '[]') };
  if (p) {
    favs.clear(); (p.favs || []).forEach((c) => favs.add(c));
    hidden.clear(); (p.hidden || []).forEach((c) => hidden.add(c));
  }
  renderProfiles();
  renderChannels();
  if (recDlg.open) renderRecordings();
}

function renderProfiles() {
  $('#profile').replaceChildren(new Option('Just this device', ''), ...Object.keys(profiles).sort().map((n) => new Option(n, n)), new Option('Add a person…', '+'));
  $('#profile').value = profileName;
  $('#profile-del').hidden = !profileName;
}

$('#profile').addEventListener('change', async (e) => {
  if (e.target.value !== '+') { useProfile(e.target.value); return; }
  const name = (prompt('Name (up to 20 letters or digits). Starts with the favorites shown now.') || '').trim();
  if (!name) { renderProfiles(); return; }
  try {
    profiles = await postJSON('/api/profiles', { name, favs: [...favs], hidden: [...hidden] });
    if (!profiles[name]) throw new Error('10 people at most');
    useProfile(name);
  } catch (err) { alert(err.message); renderProfiles(); }
});
$('#profile-del').addEventListener('click', async () => {
  if (!confirm(`Remove ${profileName}? Favorites and resume points for this person are forgotten.`)) return;
  try { profiles = await postJSON('/api/profiles', { name: profileName, remove: true }); } catch { /* shown below */ }
  useProfile('');
});

api('/api/profiles').then((p) => {
  profiles = p || {};
  if (profileName && !profiles[profileName]) profileName = '';
  if (profileName) useProfile(profileName); else renderProfiles();
}).catch(renderProfiles);
