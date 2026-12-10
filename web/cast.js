'use strict';
// Cast button: AirPlay (Safari) and Chromecast (Chrome, https pages only). The TV gets a
// short-lived link to this session's video from /api/cast, never the sign-in.
let castingNow = false;
let castLink = null; // fetched when the menu opens, so the picker opens within the tap (browsers require that)
const canAirPlay = 'WebKitPlaybackTargetAvailabilityEvent' in window;
const chromeBrowser = /Chrome\//.test(navigator.userAgent) && !/Edg\/|OPR\//.test(navigator.userAgent);
const canChromecast = chromeBrowser && window.isSecureContext;
const castMenu = $('#cast-menu');

function showCastButton() { $('#cast-btn').hidden = !(session && (canAirPlay || canChromecast)); }
video.addEventListener('playing', showCastButton);
video.addEventListener('emptied', () => { castingNow = false; showCastButton(); }); // a new channel or recording here ends casting

function loadCastSDK() {
  if (window.cast && cast.framework) return Promise.resolve();
  return new Promise((resolve, reject) => {
    window.__onGCastApiAvailable = (ok) => (ok ? resolve() : reject(new Error('Chromecast is not available in this browser')));
    const s = document.createElement('script');
    s.src = 'https://www.gstatic.com/cv/js/sender/v1/cast_sender.js?loadCastFramework=1'; // Google's script, loaded only when Cast is opened
    s.onerror = () => reject(new Error('Could not load Chromecast support'));
    document.head.append(s);
  });
}

function castItem(text, fn) { const b = el('button', null, text); b.type = 'button'; b.setAttribute('role', 'menuitem'); b.addEventListener('click', () => { castMenu.hidden = true; fn(); }); return b; }

function airPlay() {
  if (!castLink) return;
  if (hls) { hls.destroy(); hls = null; } // AirPlay needs Safari's own player, not hls.js
  video.src = location.origin + castLink;
  video.play().catch(() => {});
  video.webkitShowPlaybackTargetPicker();
}
video.addEventListener('webkitcurrentplaybacktargetiswirelesschanged', () => { castingNow = !!video.webkitCurrentPlaybackTargetIsWireless; });

function chromecast() {
  const ctx = cast.framework.CastContext.getInstance();
  ctx.setOptions({ receiverApplicationId: chrome.cast.media.DEFAULT_MEDIA_RECEIVER_APP_ID, autoJoinPolicy: chrome.cast.AutoJoinPolicy.ORIGIN_SCOPED });
  ctx.requestSession().then(() => {
    const info = new chrome.cast.media.MediaInfo(location.origin + castLink, 'application/x-mpegurl');
    info.streamType = chrome.cast.media.StreamType.LIVE;
    info.hlsSegmentFormat = chrome.cast.media.HlsSegmentFormat.TS;
    info.metadata = new chrome.cast.media.GenericMediaMetadata();
    info.metadata.title = 'SignalHop · ' + (current || 'recording');
    return ctx.getCurrentSession().loadMedia(new chrome.cast.media.LoadRequest(info));
  }).then(() => {
    castingNow = true;
    video.pause();
    toast('cast', 'Playing on the TV. Changing the channel here stops casting.', 'info');
  }).catch((e) => { if (e !== 'cancel') toast('cast', 'Casting did not start: ' + (e.description || e.code || e.message || e), 'warning'); });
}

$('#cast-btn').addEventListener('click', async () => {
  if (!castMenu.hidden) { castMenu.hidden = true; return; }
  castMenu.replaceChildren(el('p', 'hint', 'Getting ready…'));
  castMenu.hidden = false;
  try {
    castLink = (await postJSON('/api/cast', { session })).playlist;
    if (canChromecast) await loadCastSDK();
  } catch (e) { castMenu.replaceChildren(el('p', 'hint', e.message)); return; }
  const items = [];
  if (canAirPlay) items.push(castItem('📺 AirPlay', airPlay));
  if (canChromecast) items.push(castItem('📡 Chromecast', chromecast));
  if (canAirPlay && !window.isSecureContext) items.push(el('p', 'hint', 'Chromecast needs SignalHop opened over https (a reverse proxy).'));
  castMenu.replaceChildren(...items);
});
document.addEventListener('click', (e) => { if (!e.target.closest('#cast-btn, #cast-menu')) castMenu.hidden = true; });
