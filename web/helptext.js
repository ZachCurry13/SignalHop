'use strict';
// The words of the Help guide and the welcome tour. Plain words, short, one topic each.
const HELP = [
  ['⌨️ Quick keys', `<table>
    <tr><td><kbd>5</kbd><kbd>.</kbd><kbd>1</kbd></td><td>Go to channel 5.1: type the number (<kbd>Enter</kbd> goes at once)</td></tr>
    <tr><td><kbd>↑</kbd> <kbd>↓</kbd></td><td>Channel up / down</td></tr>
    <tr><td><kbd>Backspace</kbd></td><td>Previous channel</td></tr>
    <tr><td><kbd>Space</kbd></td><td>Pause / play</td></tr>
    <tr><td><kbd>←</kbd> <kbd>→</kbd></td><td>Back 10 seconds / ahead 30 seconds</td></tr>
    <tr><td><kbd>F</kbd> · <kbd>C</kbd> · <kbd>M</kbd></td><td>Full screen · captions · mute</td></tr>
    <tr><td><kbd>G</kbd> · <kbd>R</kbd> · <kbd>?</kbd></td><td>Guide · Recordings · this Help</td></tr>
    <tr><td>Swipe ← →</td><td>On a phone: swipe on the picture to change channel</td></tr>
  </table>`],
  ['📺 Watching TV', `<p>Tap a channel in the list (on a phone, the list is below the picture). The last channel opens again next time.</p>
    <p><b>High</b> is full quality; <b>Mobile</b> uses less data, for phones or slow Wi-Fi. <b>Audio</b> sends only the sound (about 1/30th of the data of High), for slow connections or listening with the screen off. If the picture keeps stopping, SignalHop offers the next lower one. If it stops altogether, SignalHop tries again by itself for about 45 seconds.</p>
    <p><b>CC</b> turns on captions and <b>Audio</b> picks another language, when the channel has them. <b>↩</b> goes back to the previous channel.</p>
    <p><b>Sleep</b> stops the TV after 30, 60 or 90 minutes, or when the show ends. <b>PiP</b> keeps a small picture on top of other windows.</p>`],
  ['⭐ Favorites and hidden channels', `<p><b>Favorite:</b> tap ☆ next to a channel. Favorites stay at the top of the list.</p>
    <p><b>Hide:</b> right-click a channel (press and hold on a phone).</p>
    <p><b>Unhide:</b> tap <b>“hidden · Show”</b> at the bottom of the channel list. Hidden channels then show faded, each with an <b>Unhide</b> button.</p>
    <p>Favorites and hidden channels are saved in each browser, so each device has its own. To keep them per person instead, pick a name in <b>⚙ Settings → Who's watching</b> (it also keeps each person's place in recordings).</p>`],
  ['📅 Guide and search', `<p><b>Guide</b> shows three hours on every channel; <b>Tonight</b> and <b>Tomorrow</b> move it ahead. Tap a show to see what it is about, watch it, record it, record the whole series, or get a <b>🔔 reminder</b> 10 minutes before it starts (on every open SignalHop page and TV).</p>
    <p><b>Movies</b>, <b>Sports</b>, <b>News</b> and <b>Kids</b> list everything of that kind in the next two days.</p>
    <p>The search box at the top of the Guide finds a show in the next two days, which is as far as the free guide reaches. Each airing has a <b>Record</b> button.</p>`],
  ['⏸ Pause and rewind', `<p>The bar under the picture pauses live TV (⏸), jumps back 10 seconds or ahead 30, and <b>Live</b> catches up. Tap anywhere on the bar to jump there.</p>
    <p>You can go back up to 3½ hours when a recordings folder is set up, otherwise 10 minutes. A paused channel keeps its tuner.</p>`],
  ['● Recording and series', `<p><b>● Record</b> (on the picture) saves the show that is on now, to the end. After a minute of watching, it also offers to keep the part you already watched. In the Guide, tap a show for <b>Record this show</b> or <b>Record series</b> (new episodes only, or every episode once).</p>
    <p><b>Recordings</b> lists what was recorded, what is planned and your rules. <b>Rules</b> records a channel at a set time, once, daily, on weekdays or weekly.</p>
    <p><b>Follow a team, or record by words</b> (in Recordings → Rules) records every game with a team's name, or every show with words like <i>Christmas</i>, on any channel.</p>
    <p><b>Edit</b> on a rule changes it: the channel, time, how many episodes to keep, how early to start and how late to end, and its priority when tuners run out. When a station moves a planned show, the recording follows.</p>
    <p><b>Continue watching</b> at the top of Recordings picks up where you stopped. <b>Download…</b> saves a recording on your phone or computer, full size or smaller for a phone.</p>
    <p><b>✂ Clip</b> (in the bar under the picture) cuts a part out of live TV or a recording: move the picture to where it starts and tap <b>Start here</b>, move to where it ends and tap <b>End here</b>, then <b>Save clip</b>. <b>Save to phone</b> gets it as an MP4; it is also in Recordings, marked <b>✂ Clip</b>.</p>
    <p>Recordings are saved in the recordings folder in the layout Plex, Jellyfin and Emby read, and by default shrunk to AV1. <b>Skip ad</b> appears where an ad break was guessed; it is not always right. <b>Skip intro</b> and <b>Skip credits</b> appear once two recordings of a show exist: their theme and end music are compared. <b>⚙ Settings → Recording → Library folders</b> picks where shows and movies go.</p>
    <p>A recording takes a tuner when it needs one. A minute before, anyone watching the channel it will stop sees a warning.</p>`],
  ['🧹 Cleanup, library refresh and alerts', `<p>All three are in <b>⚙ Settings</b> (Cleanup and space, Plex, Jellyfin or Emby, and Alerts) and are off until turned on. Changes save at once; the steps for finding a Plex token are next to it.</p>
    <p><b>Cleanup</b> deletes the oldest recordings when free space is low, and recordings watched to the end 30 days later. It never deletes clips. What it deleted is listed under <b>Recorded → Cleaned up</b>.</p>
    <p><b>Library refresh</b> tells Plex, Jellyfin or Emby about each new recording, so it shows up there within a minute. <b>Test</b> checks the address and key.</p>
    <p><b>Alerts</b> send a message to your phone (with the free ntfy app) when a recording fails or is missed, or the disk is nearly full.</p>`],
  ['🔲 Multiview', `<p><b>Multiview</b> shows channels side by side: two on a two-tuner model, up to four on a four-tuner model. On a phone, it is in <b>⚙ Settings</b>.</p>
    <p>Tap 🔊 on the picture you want to hear. <b>CC</b> turns captions on for that picture only, <b>⤢</b> goes back to one channel, and <b>✕</b> closes a picture. Channels tapped in the list go to the picture with sound.</p>`],
  ['📺 TVs, other apps and casting', `<p><b>TV remote mode</b> is a page for a TV's web browser, used with the remote's arrows and OK. LG, Fire TV and Sony TV browsers open it by themselves; the button below turns it on for this device. LG TVs can also install the SignalHop app from the release page; on a rooted LG TV, the README's one-line setup command installs it, saves this address, and keeps the app updated at each TV start.</p>
    <p><b>Watch in other apps</b> (⚙ Settings → Other apps) gives links for VLC, Kodi, TiviMate and similar apps. Anyone with the links can watch, so keep them at home.</p>
    <p><b>Cast</b> appears while watching, when this browser can cast: AirPlay in Safari, Chromecast in Chrome (only when SignalHop is opened over https).</p>`],
  ['✨ AI on your NAS', `<p>Off until turned on in <b>⚙ Settings → AI</b>. Everything stays on your network.</p>
    <p><b>Smart guide</b> uses an Ollama server you already run. In the Guide, type a question such as <i>movies tonight</i> and press <b>✨ Ask</b> or Enter. The AI only turns the question into a search; the shows always come from the real guide. <b>✨ Tonight</b> picks three shows from your favorite channels.</p>
    <p><b>AI captions</b> use the built-in Whisper (download its speech model once in ⚙ Settings → AI) or a Whisper server: recordings saved without captions get them (or press <b>Make captions</b>), <b>CC</b> shows them, and <b>Search what was said</b> in Recordings finds words in them. On a live channel without captions, <b>CC</b> shows AI captions about 10 seconds behind the picture. On the TV, <b>✨ Ask</b> is among the list's buttons.</p>`],
  ['📡 Antenna and signal', `<p><b>Antenna</b> is for aiming the antenna with a phone in your hand. Pick a station, turn the antenna slowly, and watch <b>Quality</b>: aim for above 80%. <b>Tone</b> beeps higher as it improves.</p>
    <p><b>Check all stations</b> scores the spot you are in; save each spot to compare them in <b>Best spots</b>.</p>`],
  ['🎛️ Tuners: who is using them', `<p>The badge at the top shows how many tuners are in use. <b>⚙ Settings → Tuner and channels</b> says what each one is doing: this browser, another viewer, a recording, Plex, or another device such as a TV.</p>
    <p>Everyone watching the same channel in SignalHop shares one tuner, and <b>👁 2 watching</b> on the picture says how many are. <b>“All tuners are busy”</b> means every tuner is showing a different channel.</p>
    <p><b>Scan for channels</b> (in the same panel) looks for channels again after moving the antenna. It takes every tuner for a few minutes.</p>
    <p><b>Stop</b> ends SignalHop's use of a tuner. <b>Free tuner</b> takes a tuner back from another device; that device's picture stops.</p>`],
  ['👥 Who’s in it, stats, SignalHop down', `<p><b>Who's in it</b> (over the picture) lists the cast of the show on now, from TVmaze or Wikidata; tap a person to see what else they've been in. Sports, news and local shows usually have none.</p>
    <p><b>Stats for nerds</b> (⚙ Settings → Playback) shows the broadcast's resolution, sound and bitrate, the signal, and what this device plays.</p>
    <p>If SignalHop is down, the installed app still opens and offers each channel in the <b>VLC</b> app, straight from the tuner.</p>`],
  ['🏈 Score, lock, backup', `<p>During an NFL, college, NBA, WNBA, NHL or MLB game, a <b>score bar</b> shows during what looks like an ad break (a guess, so it can miss one) and for 10 seconds when you tap the picture (<b>Info</b> on a TV remote). <b>⚙ Settings → Playback</b> can show it the whole game, or turn it off.</p>
    <p><b>🔒 Channel lock</b> (⚙ Settings → Channel lock) asks for the PIN before those channels or their recordings play, on every device. On a TV, type it with the number buttons, then OK.</p>
    <p><b>💾 Back up or restore</b> (in ⚙ Settings) saves favorites, people, display choices and recording rules in one file.</p>`],
];

const TOUR = [
  ['👋 Welcome to SignalHop', '<p>Watch live TV from your antenna in any browser, on any device at home.</p><p><b>To start:</b> tap a channel in the list on the right (below the picture on a phone).</p>'],
  ['📅 Find something to watch', '<p><b>Guide</b> shows what is on now and next on every channel.</p><p>Its search box finds a show in the next two days. Tap a show to watch it or record it.</p>'],
  ['⏸ Pause, rewind, record', '<p>⏸ pauses live TV. <b>−10s</b> and <b>+30s</b> jump back and ahead; <b>Live</b> catches up.</p><p><b>● Record</b> saves the show that is on. After a minute of watching it also offers to keep the part you already watched. Find it in <b>Recordings</b>.</p><p><b>✂ Clip</b> cuts part of live TV or of a recording: move the picture to where it starts, tap <b>Start here</b>, move to where it ends, tap <b>End here</b>, then <b>Save clip</b>. Use <b>Save to phone</b> or the Download menu in Recordings to get it as an MP4.</p>'],
  ['🔲 Watch more than one', '<p><b>Multiview</b> puts channels side by side. Tap 🔊 on the one you want to hear.</p><p>Everyone watching the same channel shares one tuner.</p>'],
  ['⭐ Make the list yours', '<p>Tap ☆ to make a favorite: favorites stay at the top.</p><p>To hide a channel, right-click it (press and hold on a phone). Bring it back with <b>“hidden · Show”</b> at the bottom of the list.</p><p>Stuck? <b>? Help</b> at the top right explains everything.</p>'],
];
