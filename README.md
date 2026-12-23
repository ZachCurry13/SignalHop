# SignalHop

A small, single-container web player for live over-the-air TV from an HDHomeRun
tuner (built for the two-tuner Duo). It opens in any desktop or phone browser on the
home network or over a VPN.

- Finds the HDHomeRun by itself: no address to look up (see **Finding the tuner**).
- **Antenna screen** for aiming the antenna: live signal readings with peak marks, a
  2-minute graph and an optional tone, and a check of every station that gives each
  antenna spot an overall score and ranks the best spots.
- Signal pill for the channel being watched, a notice when the signal turns weak, and
  what each tuner is doing; any tuner can be freed, even one another device holds.
- Shares tuners: everyone watching (or recording) the same channel uses one tuner. The
  picture shows **👁 2 watching** when more than one SignalHop viewer (or Plex stream) is
  on the channel; the TV shows it in the channel banner.
- **Scan for channels** (Antenna or Cable) in **⚙ Settings → Tuner and channels**, with
  progress; the channel list reloads when it ends. A scan takes every tuner for a few
  minutes and does not start while something records.
- Channel logos in the channel list and the TV guide, and show pictures in Guide search
  results and the TV guide's details, from the guide's own pictures (SiliconDust's image
  server; other addresses are ignored).
- **Multiview:** several channels side by side, one with sound, captions per picture.
- Favorites, hidden channels, search, what's on now and next, a guide about two days ahead,
  and the last channel reopens.
- Captions (CC) and a choice of audio track (for example Spanish or described video).
- Type a channel number, keyboard and swipe channel changes, previous channel, sleep
  timer, picture-in-picture, full screen, and an icon for the phone home screen. On phones the
  main places sit in a bottom bar (Watch, Guide, Recordings, Settings).
- Reconnects by itself when a stream drops, and offers a lower quality when the
  connection is too slow.
- Dark and light themes, bigger text and caption sizes.
- A score bar during NFL, college, NBA, WNBA, NHL and MLB games; reminders; Movies,
  Sports, News and Kids lists; follow-a-team and word recordings with priorities.
- People in the house with their own favorites and resume points, a PIN lock for
  channels, settings backup, and downloads of recordings (full size or for a phone).
- Converts the tuner's MPEG-2/AC3 broadcast to browser-friendly H.264/AAC HLS with `ffmpeg`,
  optionally on the GPU. **High** (original resolution, deinterlaced), **Mobile** (720p, about 3 Mbps), or **Audio** (sound only).
- Pause and rewind live TV: up to 3½ hours with a recordings folder, 10 minutes without.
- Records shows, whole series (new or all episodes) or a channel at a set time, and
  saves them in the folder layout Plex, Jellyfin and Emby expect, optionally shrunk to AV1.
- Without a recordings folder, live video chunks are written to RAM (`tmpfs`) only.
- Starts fast and frees tuners when needed: a channel just left (by switching or closing the page)
  keeps running for 45 seconds, so going back or reopening is instant, but it hands its tuner to
  anything else that needs one at once. A stream nobody fetches for 15 seconds stops.
- Images for x86-64 and 64-bit ARM.

## Security: home network only

SignalHop is built for a trusted home network. Do not expose its port to the internet.
For access away from home, connect through a VPN (such as WireGuard) or put it behind an
HTTPS reverse proxy that has its own sign-in. Links for other apps (`/iptv/…`, off by
default) and cast links (`/cast/…`) work without signing in, by a secret in the link, so
a reverse proxy should not pass `/iptv/` to the internet. The LG setup script
(`/tv-setup.sh`) is also open: it holds nothing private.

Another website open in the same browser cannot change anything here: SignalHop refuses
requests that come from other pages. A reverse proxy that serves SignalHop over plain
`http` must pass on the `Host` header, or its own page is refused too.

Optional built-in sign-in: set **both** `SIGNALHOP_USERNAME` and `SIGNALHOP_PASSWORD`.
They are applied at every start. Without them SignalHop runs with no sign-in and says so in
its log. After 5 wrong passwords from one address, that address must wait 15 minutes. With a
`/config` folder, sign-ins last 30 days and survive restarts (only a hash of each sign-in is
stored); without one, a restart signs everyone out.

## Finding the tuner

Nothing needs to be set. At start, SignalHop:

1. asks SiliconDust's discovery service (`api.hdhomerun.com`, the same lookup the official
   HDHomeRun app uses), which lists tuners behind the same internet address; then
2. if that finds none, sends a discovery broadcast on the local network (this only reaches
   the LAN when the container uses host networking).

Every address found is checked by asking it for `/discover.json` before it is used. If
nothing is found, SignalHop keeps trying every 30 seconds, and **⚙ Settings → Tuner and channels** in the
page can search again or take an address typed in by hand. With more than one tuner, the
first one found is used, and the others are offered in **⚙ Settings → Tuner and channels**.

## Using it

- **Antenna:** opens a full-screen view made for standing at the antenna with a phone.
  Pick a station, then turn the antenna slowly. Quality matters more than strength: a very
  strong signal can still be poor. Aim for quality above 80% and error-free (symbol quality)
  at 100%. The white mark keeps the best reading, the graph shows the last 2 minutes, and
  **Tone** beeps higher as quality improves.
  **Check all stations** tunes one channel per station (about 3 to 5 seconds each) and shows
  how each changed since the last check. It also gives the spot an **overall** score: the
  average quality of all stations, with a station that doesn't lock counted as 0%, so
  losing a station pulls the score down. Each check can be named ("Attic, facing north"),
  and **Best spots** ranks all saved checks: try a spot, check, move, and check again.
  It uses one tuner and does not play video. Tapping the signal pill opens the same screen.
  Below the graph, a bar per day shows the station's average quality over the last 60
  days, from whenever it was watched; a drop of 10 points or more is called out.
- **Channels:** one compact row per channel: logo, number, name, the show on now with a
  bar for how far in it is, and what's next. Tap the star to make a favorite. Right-click a channel (or press and hold on
  a phone) to hide it. To bring one back, tap **hidden · Show** at the bottom of the channel
  list, then **Unhide** next to the channel. The
  search box matches channel numbers, names and the show on now.
  Favorites, hidden channels, captions, theme, saved antenna spots and the last channel
  are kept in each browser, unless a person is picked in **Who's watching** (below).
- **Keys:** type a channel number (such as `5.1`; Enter jumps at once), Up/Down change
  channel, Backspace goes back to the previous channel, Space pauses, Left/Right jump back
  10 seconds or ahead 30, F full screen, C captions, M mute, G Guide, R Recordings, ? Help.
  On a phone, swipe left or right on the video. The **↩** button also goes back.
- **Help:** the **? Help** button at the top right (only **?** on smaller screens), or the
  ? key, opens a short user guide
  with a search box and the quick keys. A welcome tour opens on each browser's first visit;
  Help can show it again.
- **Sleep** stops playback and frees the tuner after 30, 60 or 90 minutes, or when the
  show ends (each tap moves to the next choice).
- **PiP** (picture-in-picture) appears where the browser supports it.
- **⚙ Settings** opens on a short list of topics (Look and text, Playback, Who's watching,
  Channel lock, Recording, Cleanup and space, Alerts, Tuner and channels, AI, Plex/Jellyfin/Emby,
  Other apps, Back up, About). Each opens its own page; changes save at once, with no Save
  button. On wide screens the list and the open page sit side by side.
- **Buttons over the picture** fade after about 4 seconds of playing; a tap on the
  picture (the first tap only brings them back), a mouse move or a key shows them again.
  They stay while paused, while a menu from them is open, or while a mouse pointer rests on
  them; **Skip ad** always stays.
- **After an update**, a page left open says so, with a **Reload** button, until it is
  reloaded or the notice is closed; the TV app reloads itself at the next channel change.
- **Guide** shows three hours on every channel, with a line at the current time; **Now**,
  **Tonight** and **Tomorrow** buttons move it up to about two days ahead. Tapping a show
  shows its picture and description and offers watching, recording, or a **reminder**.
  Its search box finds shows in the next two days (all the free guide data covers),
  grouped by show, with every airing and buttons to record one or the series. **Movies**,
  **Sports**, **News** and **Kids** list everything of that kind in the next two days.
- **Reminders:** about 10 minutes before a show with a reminder starts, every open
  SignalHop page and TV says so (pages with a **Watch** button).
- **Score bar:** while an NFL, college football, NBA, WNBA, college basketball, NHL or
  MLB game is on, a small score bar can show over the picture, on the page and on TVs.
  By default it shows during what looks like an ad break, and for 10 seconds after a tap
  on the picture (**Info** on a TV remote). The break is a guess: broadcasts put a short
  black, silent moment around each ad, so the bar shows at one and hides about a minute
  after the last, once the game is back. It can miss a break, or show briefly after a
  fade to black in the game. The guess only listens to a channel already being watched
  or recorded (never takes a tuner), stops when nobody watches, and uses a small part
  of one processor core. **⚙ Settings → Playback** can show it for the whole game
  instead, or turn it off. It stays hidden while the picture is 30 seconds or more behind
  live, so it gives nothing away. The score comes from ESPN's public scoreboard (`site.api.espn.com`):
  the server asks for the league's scoreboard every 30 seconds while someone watches the
  game, and sends nothing else. It is unofficial: if ESPN changes or blocks it, the bar
  just doesn't show.
- **Who's in it** (button over the picture): the cast of the show on now, with guest stars
  of the episode when the guide gives its season and number, and what else each person
  has been in. TV shows come from [TVmaze](https://www.tvmaze.com), movies from
  [Wikidata](https://www.wikidata.org); both are free and need no account. The server
  sends only the show's title (and season and episode) and keeps answers a day; pictures
  load straight from those sites in the viewer's browser. Live sports, news and local
  shows usually have no cast list, and a show sharing another's name can be mixed up.
- **Stats for nerds** (⚙ Settings → Playback, per device): a box over the picture with the
  broadcast's resolution, frame rate, video and sound format and incoming bitrate, the
  signal, the quality and whether the GPU converts, and what this device plays (size,
  network speed, buffer, dropped frames).
- **Multiview** shows several channels side by side: two on a two-tuner model, up to four
  on a four-tuner model. On phones it opens from **⚙ Settings**, with the pictures in one
  column. Tap 🔊 on a picture to hear it (the others go silent), **CC** for its captions, **⤢** to go back to one channel, **✕** to close it.
  Channels picked from the list go to the picture with sound. Pictures use Mobile quality,
  since each one is converted by the server at the same time. A picture whose stream drops
  is tried again by itself.
- **Tuner and channels** (under ⚙ Settings) shows what each tuner is doing: this browser, another SignalHop viewer,
  a recording, Plex (through SignalHop), or another device such as a TV, the HDHomeRun app
  or another recorder. **Stop** ends SignalHop's use of a tuner (everyone sharing it).
  **Free tuner** makes the tuner drop whatever another device is watching, after asking:
  that device's picture stops. Each tuner also names the kinds of device watching
  through SignalHop (such as "LG TV, iPhone"), and when every tuner is busy, this panel
  opens by itself.
- **Other pages under ⚙ Settings:**
  - **Look and text:** the theme, text size (this device, and TVs), and caption size and box.
  - **Who's watching:** people in the house, each with their own favorites, hidden
    channels and places to resume recordings (kept in `/config`). The TV app uses the
    shared ones.
  - **Playback → Keep the next favorite ready** (off by default): after 15 seconds on a channel, the
    next favorite starts on a free tuner, so changing to it is instant. It gives the
    tuner up whenever SignalHop needs one, but apps outside SignalHop then find that
    tuner busy.
  - **Channel lock:** a PIN (4 to 8 digits) that locked channels ask for on every
    page and TV (on a TV, type it with the number buttons, then OK). After 5 wrong
    PINs, it waits a minute. Recordings of locked channels ask too, also for clips of them
    and downloads; the Antenna screen does not (it shows no picture). Links for other apps
    (IPTV, the Plex tuner) are not locked.
  - **Back up or restore:** one file with favorites, people, display choices,
    recording rules and recording settings. The library key, alert address, AI settings
    and the channel lock are not in it.
- **CC and Audio** buttons appear when the channel sends captions or has more than one
  audio track. Changing the audio track restarts the stream for a couple of seconds.
- **Notices:** a weak signal on the channel being watched (quality under 60%) links to the
  Antenna screen; repeated stalls offer the next lower quality. When a channel's or
  recording's stream drops, or SignalHop restarts, it is tried again for about 45 seconds
  (a recording goes on where it was); the TV app waits for SignalHop for as long as it takes.
- **Now playing** and the **Guide** come from SiliconDust's guide service. To use it, SignalHop sends the
  tuner's own guide access code (`DeviceAuth`, read from the tuner) to `api.hdhomerun.com`,
  as the official HDHomeRun app does. If the service is unreachable, the lines just don't show.
  Channel logos and show pictures load straight from SiliconDust's image server
  (`img.hdhomerun.com`) in each viewer's browser.
- **Home screen:** use the browser's "Add to Home Screen". On iPhone it then opens full
  screen. Over plain `http`, Android adds a shortcut rather than a full app install;
  **Install app** explains the Chrome setting that allows it. For an install with no
  setting, reach SignalHop over `https`: for example Tailscale's HTTPS certificates with
  `tailscale serve --bg <port>` on the NAS give an `https://<name>.<tailnet>.ts.net`
  address (each phone then needs Tailscale on), or a reverse proxy with its own domain.
- **When SignalHop is down:** an installed app (one installed over `https` or with the
  Chrome setting) keeps a copy of the page, the channel list and the tuner's address, from
  the second time it is opened. If SignalHop doesn't answer within about 4 seconds, the app
  opens from that copy and offers each channel as a link that plays straight from the tuner
  in the free **VLC** app (browsers can't play the broadcast
  format; VLC can). The copy is used only when SignalHop doesn't answer, so updates show
  at once. Recordings, the guide and rewind come back with SignalHop.

## Recording and rewind

Recording turns on when a writable folder is mounted at `/recordings` (or at the path in
`RECORDINGS_DIR`). If nothing is there but another writable folder is mounted (for example
at `/media` by mistake), **⚙ Settings → Recording** offers **Record in /media**. The choice
is saved in `/config` and SignalHop restarts itself in a few seconds; `RECORDINGS_DIR`,
when set, still wins. Two ways to use it:

- **A whole media library** (recommended): mount the library's top folder, the one that
  holds its TV and movies folders. Then, in **⚙ Settings → Recording → Library
  folders**, **Browse…** to pick the TV shows folder and the movies folder. The browser shows
  only folders, with how many videos each holds, and cannot leave the mounted folder;
  anyone who can open SignalHop can see those folder names.
- **One folder:** mount, for example, a library's TV folder; movies then go to `Movies/`
  inside it.

SignalHop's own files (the schedule, broadcasts being converted, the rewind buffer) stay
in `.signalhop` at the top of the mounted folder. Changing the mount later starts a new
schedule unless that `.signalhop` folder is moved along.

- **Record:** the Record button records the show on now until it ends. After a minute or
  more of watching, it also offers to keep what was already watched (the show so far, or
  the last few minutes) as its own clip, taken from the rewind buffer. Tapping a show in
  the Guide offers recording that show, or the series (new episodes only, or every episode
  once), each at its first airing. **Recordings → Rules** records a channel at a set time, once, daily,
  on weekdays or weekly. The guide reaches about two days ahead, so series recordings are
  planned that far ahead and topped up as the guide moves on. It is read again every hour:
  when a station moves or lengthens a planned show, the recording follows. A show the guide
  gives neither an episode number nor an episode title counts as new each time it is on. **Edit** on a rule changes
  it in place and plans its upcoming recordings again; recordings already made stay.
- **Clips:** **✂ Clip** in the rewind bar (live TV, or a saved recording being played)
  picks a start and an end and saves that part as an MP4 in a `Clips` folder, ready to
  download (marked **✂ Clip** in Recordings). Cutting a saved recording re-encodes it, so it takes a little while.
- **Follow a team, or record by words:** in **Recordings → Rules**, words such as a team's
  name record every show whose title or episode title has them, on any channel. "Sports
  only" limits them to games (the guide names the teams there, e.g. "Vikings at Bears");
  "Every show" catches anything, such as "Christmas". A movie is recorded once.
- **Priority:** each rule can be Normal, High or Highest. When more recordings overlap
  than there are tuners, recordings under way keep going, then higher priority wins, then
  the earlier start.
- **Padding:** recordings start 1 minute early and end 2 minutes late (changeable), and a
  rule can set its own.
- **After a crash or restart:** a show still on the air carries on recording into the
  same file within about 15 seconds of SignalHop starting again, with a note saying so.
  Watching that channel meanwhile still joins at the live point, not where the recording
  began.
  The time it was down is missing from the recording, and the finished file simply
  plays on past it. One that ended meanwhile is kept, marked as maybe incomplete, and
  converted as usual. This needs the container to restart by itself
  (`restart: unless-stopped`, or Restart Policy "Unless Stopped" on TrueNAS).
- **Tuners:** a recording gets a tuner even when every tuner is in use: it takes the tuner
  that has been showing one channel the longest (everyone watching that channel, Plex
  included, stops), and about a minute before, viewers of that channel see a notice. When more recordings overlap
  than there are tuners, the lower-priority (or later) ones are marked and wait. Watching a channel that is
  being recorded shares the recording's tuner and needs no second one.
- **The Recordings list:** a **Continue watching** row (on the page and the TV app) for
  recordings stopped part way; recordings of the same series grouped under one poster
  from the guide (its clips in a group of their own), with a dot on unwatched ones. Shows that were missed or failed are listed
  at the top for a week, with the reason. **Download…** saves the recording as is,
  or a **smaller copy for a phone** (480p MP4, made while it downloads, one at a time;
  it keeps the server's processor busy, so it is slow on small NAS boxes).
- **Names:** `Show/Season 01/Show - S01E04 - Episode.mkv`; shows the guide numbers by
  date get `Show/Season 2026/Show - 2026-12-10 - Episode.mkv`, with the day the episode first aired; movies get
  `Title (Year)/Title (Year).mkv` in the movies folder, or no year when the guide has none (movies
  from before 1970). Captions are saved beside the video as
  `.en.srt`. Names come from the guide; media servers then match them to their own data.
  When the folder already holds the show or movie under a tagged name such as `Show {tmdb-1234}` or
  `Show [tvdb-5678]`, recordings go into that folder, so an existing library keeps its match.
  Cleanup only ever deletes SignalHop's own recordings.
- **Format:** **AV1** (default) converts each finished recording at low priority with
  SVT-AV1 on the processor (or the GPU, when it passes a test encode), usually to a
  fraction of the broadcast's size. **Original** keeps the broadcast as is, only moved into
  an `.mkv` file. A finished file is checked against the recorded length; if conversion
  fails, the broadcast file is kept and **Try again** is offered.
- **Ad breaks (experimental):** short black, silent moments are used to guess ad breaks,
  shown as a **Skip ad** button when watching. **Cut ads** removes them from the saved
  file instead (AV1 only, off by default); a wrong guess cuts part of the show.
- **Intros and credits (experimental):** found by comparing a recording's sound with an
  earlier recording of the same show: the theme and the end music repeat, the episode
  does not. Only the first 10 minutes after the scheduled start and the last 6 before the
  scheduled end are compared, so the show before or after is never taken for this one.
  A show's first recording gets them once a second one is saved. Not done when ads are cut.
  **Skip intro** and **Skip credits** appear when watching, on the page and the TV (OK on
  the remote).
- **Marks in the files:** ad breaks, intro and credits are saved as chapters in the file
  and in an `.edl` file beside it (ads as commercial breaks, intro and credits as scene
  markers), which Kodi and Jellyfin can use. Plex reads neither: it finds intros and
  credits itself (with Plex Pass) and does not skip ads.
- **Rewind:** pause, back 10 s, forward 30 s, or tap the bar. With `/recordings` the
  last 3½ hours of the channel being watched are kept there (a few GB per hour of HD,
  depending on the picture) and deleted as playback moves on or stops; without it, 10 minutes are kept in RAM.
- **Work files** live in `/recordings/.signalhop` (with `.plexignore` and `.ignore` so
  media servers skip it): `dvr.json` holds schedules, rules and settings, `raw/` the
  broadcasts being recorded or converted. A damaged `dvr.json` is never overwritten:
  recording stays off and the log says so. Repair the file, or move it away to start with an
  empty list, then restart SignalHop.
- **Disk use:** a broadcast takes about 1 GB per hour for a standard-definition
  channel and up to about 8 GB per hour for HD while it is recorded and converted; keep a
  few times that free.
- **Cleanup (off by default, in ⚙ Settings → Cleanup and space):** a series rule can keep only its newest N recordings;
  **Delete the oldest recordings while free space is low** removes the oldest finished
  recordings until free space is back above the low-space level (50 GB by default); and
  recordings watched to the end can be deleted 30 days later. Clips, and anything recording
  or converting, are never touched. What it deleted is listed under **Recorded → Cleaned up**.
  An episode that was cleaned up, or deleted by hand, is not recorded again by a rule for 90 days.
- **Library refresh (optional):** with Plex, Jellyfin or Emby set in **⚙ Settings →
  Plex, Jellyfin or Emby** (address and Plex token or API key), each saved recording asks that server
  to look for new files, so it shows up at once. **Test** checks the address and key.
  The page has the steps for
  finding a Plex token (Plex's **Get Info → View XML**, or `PlexOnlineToken` in Plex's
  `Preferences.xml`). Use plain `http://` and port 32400 for Plex on the same network.
- **Alerts (optional):** an [ntfy](https://ntfy.sh) topic or any address that accepts a
  POST gets a short message when a recording fails or is missed, when free space is low
  (at most once a day), or for each recording saved, as chosen. Anyone who knows an ntfy
  topic can read it, so pick a long, hard-to-guess name. Outside calls wait at most 10
  seconds; after a timeout they pause for 5 minutes.
- Set `TZ` (for example `America/New_York`) so names and schedules use local dates.

## Plex, Jellyfin and Emby (optional network tuner)

Set `TUNER_PORT` (for example `5004`) and publish that port, and SignalHop also answers
like an HDHomeRun tuner on it. In Plex, Jellyfin or Emby, add a tuner by address:
`<docker-host>:<TUNER_PORT>`. Their live TV then goes through SignalHop and shares its
tuners: Plex watching a channel that is already open in SignalHop needs no extra tuner, and
**⚙ Settings → Tuner and channels** shows Plex's use. When every tuner is busy, the media server gets the same
"no tuner available" answer a real tuner gives. Plex keeps using its own guide data.

- Streams are the broadcast as is (MPEG-2 or H.264 with AC-3 audio), as from the tuner.
- This port has **no sign-in**, because media servers cannot sign in. Only publish it on
  the home network. Leave `TUNER_PORT` unset to turn it off (the default).
- SignalHop's recordings come first: a recording may stop a Plex stream to get a tuner,
  as it does for SignalHop viewers.

## TVs, other apps and casting

- **TV remote mode (`/tv`):** a page for a TV's own web browser that works like a TV: it
  opens full screen on the last channel, with a banner of what's on now and next.
  - **CH ▲▼** and the number keys change channel; **OK** or **LIST** opens the channel
    list (favorites first; **FAV** shows only favorites).
  - **GUIDE** opens a guide grid of about two days: arrows move, **CH/PAGE** pages,
    **OK** watches a show on now or offers to record a later one (or its series).
  - **REC** records the show on now, and after a minute of watching offers to keep what was
    already watched too. On a show set to record, it offers to stop or cancel that.
  - **INFO** shows the banner (for a recording, its name and how far in),
    **❚❚ ▶ ◀◀ ▶▶ ■** pause, play, go back 10 s, ahead 30 s and back to live, **CC** turns
    captions on where the TV's player has them. The colored buttons open Recordings, the
    Guide, the list and Help.
  - It is written for old TV browsers (LG webOS 4 and later) and leaves out guide search,
    Multiview, the antenna screen and settings, which stay on the full page.

  TV browsers that say so (LG webOS, Fire TV, Sony) open it automatically; **Help → Use
  TV remote mode** turns it on for any device, and **Exit TV mode** turns it off there.
  Which buttons a TV passes on to a web page depends on the TV: Help shows the code of
  the last button pressed, to check.
- **LG TV app:** each release has a `signalhop_<version>_all.ipk` that puts SignalHop in
  the TV's app bar and opens the TV page at once. On first start it looks for SignalHop
  on the home network on port 8080, or asks for the address (as typed in a browser).
  - On a rooted TV with the Homebrew Channel, one command over SSH installs or updates
    the app for SignalHop's version and saves the address in it:

    ```sh
    curl -fsS http://<signalhop-address>/tv-setup.sh | sh -s http://<signalhop-address>
    ```

    It also leaves a small updater (`/var/lib/webosbrew/init.d/50signalhop-update`) that
    the Homebrew Channel runs at each TV start: when SignalHop's version differs from the
    app's, it installs the matching app from the release page. From SignalHop it reads only
    the version number. Delete that file to stop it; its last run is logged in
    `/tmp/signalhop-update.log`. TVs set up before 1.10 get it by running the command once more.

    To open SignalHop with the remote's **TV** button, map that button with LG Input
    Hook (from the Homebrew Channel) to launch `io.github.zachcurry13.signalhop`. LG keeps
    **GUIDE** and **LIST** for itself; a key remapper can turn them into **Green** (guide)
    and **Yellow** (channel list), which the TV page uses.
  - Otherwise install it like any homebrew app: with the Homebrew Channel, or LG's
    Developer Mode app and a tool such as `ares-install`. When SignalHop is updated, the
    TV page says once that a matching app is ready.
  - To change the address, run the setup command again, or launch the app with
    `{"setup": true}`.
- **Watch in other apps (off by default):** **⚙ Settings → Other apps** gives a
  channel-list link (M3U) and a guide link (XMLTV) for apps such as VLC, Kodi,
  TiviMate or Jellyfin's Live TV. Each link carries a secret key, because those apps
  cannot sign in: anyone with the links can watch, so keep them inside your home.
  **Make new links** replaces the key; switching it off stops the links. Streams share
  tuners like the page does, and the guide reaches about two days ahead.
- **Cast:** a **Cast** button appears while something plays, when the browser can cast:
  **AirPlay** in Safari, **Chromecast** in Chrome. Chrome only offers Chromecast on
  `https` pages (a reverse proxy), and Chromecast support is Google's script, loaded
  from Google the first time Cast is opened. The TV gets a link to this one stream that
  expires after 12 hours, not the sign-in. Changing the channel in the page stops what
  the TV shows; closing the page while casting keeps it playing.

## AI on your NAS (optional)

Off until switched on in **⚙ Settings → AI**. Everything stays on the
home network. The only model SignalHop ever downloads is the built-in speech model below, and
only when its button is pressed.

- **Smart guide** uses an [Ollama](https://ollama.com) server already running on the network.
  - Switching it on looks for Ollama on this machine and on the host running the container,
    on port 11434 and on 30068 (TrueNAS's Ollama app), or uses the address entered.
  - It then tests each model Ollama already has (5.5 GB or smaller) on three fixed guide
    questions and keeps the one that answers the most correctly, the fastest one among equals.
    **Test models** runs the test again.
  - In the **Guide**, a question of two or more words gets a **✨ Ask** button (or press
    Enter): "movies tonight", "football this weekend", "christmas movies". The model only
    turns the question into a search (words, kinds of show, days, times); SignalHop corrects
    what small models often get wrong and searches the real guide, so it cannot make up shows.
    The guide reaches about two days ahead.
  - **✨ Tonight** above the guide: three picks from the favorite channels (or the first
    channels), made once an hour. The model only picks; the label (movie, sports, new
    episode) comes from the guide.
- **AI captions** turn a recording's speech into captions, with either:
  - **Built into SignalHop** (x86-64 images): whisper.cpp's command-line program is part of
    the image. **Download the speech model** fetches whisper.cpp's small English model (about
    466 MB) once from Hugging Face, checks it against its published SHA-1 and keeps it in
    `/config/models`, so a writable `/config` is needed. It runs on the GPU through Vulkan
    (Intel or AMD; give the container `/dev/dri` as for hardware encoding) and falls back to the
    processor, several times slower, if the GPU fails. **Test speech to text** says which one
    it used. It is updated along with SignalHop; the model only changes if a later release
    says so.
  - **A Whisper server on the network:** whisper.cpp's `whisper-server`, or another Whisper
    server with an OpenAI-style API (`/v1/audio/transcriptions`). Home Assistant's Wyoming
    speech servers (such as TrueNAS's Faster Whisper app) speak another protocol and do not work.
  - Recordings already keep the broadcast's own captions as `<name>.en.srt`. A recording
    saved without any (the broadcast sent none, or ad cutting left them out) has its sound sent
    to the Whisper server, and the captions are saved in that same file, where Plex, Jellyfin and
    Emby find them.
  - **CC** shows a recording's captions over the picture, on the page and on the TV.
  - **Make captions** on a saved recording without captions makes them on request.
  - **Live TV:** on a channel that sends no captions, **CC** shows AI captions, about 10
    seconds behind the picture (on the page and on the TV). Every 5 seconds the newest sound
    goes to Whisper. They follow the live point, not a rewound picture, wait while Whisper is
    busy with a recording, and stop by themselves if Whisper here is slower than live TV.
  - **Search what was said** above the Recordings list finds words in every recording's
    captions (broadcast or AI); a result opens the recording just before the line.
- The AI jobs share the GPU, so SignalHop runs one at a time.
- The TV page has the same: **✨ Ask** among the list's buttons (the TV's on-screen keyboard
  opens), tonight's picks above the guide grid, and **CC** for a recording's captions.

## Hardware encoding (optional)

Software encoding is heavy: in testing, one High stream kept about one and a half desktop
CPU cores busy (a NAS CPU may need more). With an Intel or AMD GPU passed to the app, SignalHop can encode on the GPU instead. At start it looks for
`/dev/dri/renderD128` and runs a one-second test encode. Only if that works does a switch
appear in **⚙ Settings → Playback**; it is **off** until switched on. If a stream fails on the GPU,
that stream starts again in software, so a bad driver never stops playback.

To pass the GPU in Docker Compose, add the device and the group that owns it (find its
number with `ls -ln /dev/dri` on the host):

```yaml
    devices:
      - /dev/dri:/dev/dri
    group_add:
      - "<render-group-id>"
```

NVIDIA GPUs are not supported (the image has Intel and AMD drivers only; Intel on x86-64 only).

## Settings

All settings are optional.

| Variable | Default | Meaning |
|----------|---------|---------|
| `HDHR_IP` | unset | Use this tuner address and skip discovery; the page then cannot change it |
| `PORT` | `8080` | Port the web page is served on |
| `HLS_DIR` | `/tmp/hls` | Where video chunks are written; mount it as `tmpfs` |
| `CONFIG_DIR` | `/config` | Where page choices and sign-ins are remembered |
| `TUNER_PORT` | unset | Also answer as a network tuner for Plex, Jellyfin and Emby on this port (no sign-in; see above) |
| `RECORDINGS_DIR` | `/recordings` | Recordings and the long rewind buffer; recording is off if it is not writable |
| `TZ` | UTC | Time zone for recording names and schedules |
| `SIGNALHOP_USERNAME` / `SIGNALHOP_PASSWORD` | unset | Turn on sign-in when both are set |
| `UPDATE_CHECK` | on | `off` stops the daily check for a newer release (one request to GitHub's release list a day) |

### Storage

- `/tmp/hls` (RAM, `tmpfs`): live video chunks when there is no recordings folder. Nothing
  in it is worth keeping. 10 minutes of rewind take up to about 400 MB per viewer; the
  example compose file allows 1 GB, and only what is used counts.
- `/recordings` (optional host folder: a media library's top folder, or its TV folder):
  recordings and their work files (see [Recording and rewind](#recording-and-rewind)).
- `/config` (host folder, recommended): holds `settings.json` with the tuner picked in the
  page, the hardware-encoding switch, AI settings, the recordings folder chosen in the
  page, hashes of current sign-ins, the library-refresh key and alert address (never sent
  back to the page), the key in the links for other apps, display choices, reminders,
  people (Who's watching) and the channel lock's PIN hash; `signal-history.json` (each
  channel's daily signal for 60 days); and `models/` with the
  built-in Whisper's speech model (about 466 MB, only once downloaded). Without it,
  SignalHop finds the tuner again at every start, and these are forgotten on restart.
  A damaged `settings.json` is never overwritten; the log says so. Repair or delete the
  file, then restart SignalHop.

## Run with Docker Compose

1. In `docker-compose.yml`, set the two folders (`/recordings` and `/config`) and the time
   zone, and pin a version from the Releases page (`SIGNALHOP_VERSION`).
2. Start:

   ```bash
   docker compose up -d
   ```

3. Open `http://<docker-host>:8080`.

To build from this folder instead, swap `image:` for `build: .` and run
`docker compose up -d --build`.

The image runs as UID/GID `1000:1000` by default. Any UID/GID works; set it with
`user:` in the compose file (TrueNAS uses `568:568`, the `apps` user). If `/tmp/hls` or
`/config` is not writable, SignalHop logs the folder and the UID/GID it runs as and keeps
running: without `/tmp/hls` playback fails, and without `/config` choices are not saved.

### Published image

Each version tag (`v1.2.3`) pushed to this repository builds and publishes an
image (x86-64 and 64-bit ARM) to GitHub Container Registry, as `ghcr.io/<owner>/signalhop:1.2.3` (also `1.2`
and `latest`), where `<owner>` is the repository owner in lowercase. See the
repository's **Packages** section for the exact name and tags. The example
`docker-compose.yml` uses this image.

The container never updates itself. Once a day it asks GitHub for the newest release;
when one is out, the page shows it next to the version (**v1.2.3 · v1.2.4 is out**) and
**⚙ Settings → About** says how to update. To update, pull a newer version tag. Pin an exact
version (such as `1.2.3`) rather than `latest`; TrueNAS may not re-pull a `latest` tag.
The running version shows next to the name at the top of the page (and in **⚙ Settings → About**
on phones) and in the first lines of the log. Images built by hand show `dev`.

`/healthz` answers `ok` for health checks and needs no sign-in.

### TrueNAS SCALE

Use **Apps → Discover Apps → Custom App** (the form, not "Install via YAML"). Names of
menus differ a little between TrueNAS versions.

1. **Datasets first.** Create one for SignalHop's own files, such as
   `<pool>/apps/signalhop`, and give user and group `apps` (568) permission to modify it
   and the media library SignalHop records into.
2. **Image:** repository `ghcr.io/zachcurry13/signalhop`, tag the newest version number
   from the Releases page (such as `1.2.3`), not `latest`.
3. **Environment:** `TZ` (your time zone, such as `America/New_York`); optionally
   `SIGNALHOP_USERNAME` and `SIGNALHOP_PASSWORD` for a sign-in.
4. **Network:** a free host port (such as `30880`) to container port `8080`.
5. **Storage**, all as **Host Path** (not ixVolume, which hides the files inside the apps
   dataset):
   - `/mnt/<pool>/apps/signalhop` → Mount Path **`/config`**
   - the media library's top folder, such as `/mnt/<pool>/media` → Mount Path
     **`/recordings`** (exactly; a folder mounted elsewhere, such as `/media`, is offered
     in **⚙ Settings → Recording** instead of being used)
   - optional: **tmpfs** at `/tmp/hls`, if the form offers it
6. **User and Group:** `568` and `568`.
7. **Restart Policy:** **Unless Stopped**, so SignalHop comes back by itself after a crash
   or a reboot of the NAS. A show still on the air then carries on recording into the
   same file (with a gap for the time it was down).
8. **GPU (optional):** pass the Intel or AMD GPU through, for hardware encoding and the
   built-in Whisper.
9. Save. After it starts, check:
   - **Logs:** no `WARNING` or `Recording is off` lines. Each names the folder and the
     user ID if something is not writable.
   - The page opens at `http://<nas>:<port>`, and **⚙ Settings → Recording** shows
     library folders (not "Recording is off").
   - To update later, edit the app and change only the image tag.

## Network checklist

1. **Fixed address for the tuner (recommended):** give it a DHCP reservation in the router,
   so a tuner picked in the page keeps working. If its address changes, SignalHop finds it
   again by its device ID.
2. **Firewall between VLANs:** if the tuner and the Docker host are on different VLANs,
   allow TCP port 80 (channel list, status) and TCP port 5004 (video) from the Docker host
   to the tuner.
3. **Easy name:** add a local DNS record (for example `signalhop.home`) pointing to the
   Docker host, so the bookmark works the same at home and over the VPN.

## How it works

| Path | What it does |
|------|--------------|
| `GET /api/version` | The running version (`dev` for builds by hand) |
| `GET /api/channels[?refresh=1]` | Channel list from the tuner (cached) |
| `GET /api/status[?keep=<session>][&me=<session>][&paused=<session>]` | Tuner counts and each tuner's channel, signal and user (`me`, `signalhop`, `recording`, `plex` or `other`) and how many streams share it; `keep` keeps an antenna session alive, `me` marks this viewer's tuner, `paused` holds a paused viewer's stream for 3 minutes |
| `POST /api/play` | `{session, channel, quality, audio, pin}` or `{session, recording, offset, quality, pin}`: keeps this viewer's old channel ready for 45 seconds (it gives up its tuner when one is needed), and starts the new one, at once if it was kept ready. `quality` is `high`, `mobile`, `audio` (sound only) or `antenna` (holds the channel for signal readings, no video). An optional `viewer` (any name the page picks for itself) lets a newer request end one that is still opening. Returns the playlist, the audio tracks found, how many seconds are kept for rewinding, and `age`: the seconds already there when the channel was kept ready |
| `POST /api/stop` | `{session, park}`: stops a stream; with `park`, keeps it ready for 45 seconds instead (sent when the page closes) |
| `GET /api/tuner` | Tuner in use and tuners found |
| `POST /api/tuner/search` | Search the network again |
| `POST /api/tuner` | `{host}`: switch to the tuner at that address (refused when `HDHR_IP` is set) |
| `GET /api/guide` | Shows of the next three hours per channel (at least now and next) |
| `GET /api/guide/ahead` | Shows of about the next two days per channel, for the TV guide grid |
| `GET`/`POST /api/ai` | AI settings: `{guide, ollama, captions, whisper, local}`; turning the smart guide on finds Ollama and tests its models |
| `POST /api/ai/whisper/model` | Download the built-in speech model (about 466 MB) into `/config/models` |
| `POST /api/ai/pick` | Test Ollama's models again and keep the best |
| `GET /api/ai/ask?q=` | A question in plain words: the search made of it, and the shows found |
| `GET /api/ai/tonight?ch=` | Three picks for tonight from those channels (comma-separated) |
| `POST /api/ai/whisper/test` | Run a second of silence through the built-in Whisper or the Whisper server |
| `POST /api/dvr/jobs/<id>/captions`, `GET …/cues` | Make AI captions for a recording; a recording's captions as timed lines |
| `GET /tv-setup.sh` | The LG TV setup script, for this version (no sign-in: a TV's shell cannot sign in) |
| `POST /api/tuner/stop` | `{stream}`: stop SignalHop's use of a tuner (everyone sharing it), by the tag `/api/status` gives |
| `POST /api/tuner/free` | `{tuner}` (such as `tuner1`): make the tuner drop what another device is watching, through the tuner's control port (TCP 65001) |
| `GET /api/guide/search?q=` | Shows in the next two days whose title or episode title contains `q` (2–60 letters), grouped by show |
| `GET`/`POST /api/encoder` | Hardware encoding: found, tested, on or off |
| `GET /hls/<session>/live.m3u8[?delay=<s>]`, `seg*.ts` | The stream, `delay` seconds behind live; each request resets the 15-second idle timer |
| `GET /api/dvr` | Recordings, schedule, rules, settings and free space |
| `POST /api/dvr/record` | `{channel, start}`: record the show at that time (`0`: the one on now). With `{session, earlier}`, that viewer's last `earlier` seconds (`-1`: the show so far) are saved as a clip too |
| `POST /api/clip` | `{session, from, to, title}` (seconds before now, of what this viewer can rewind to) or `{id, from, to, title, pin}` (seconds into a recording): saves that part as an MP4 in `Clips` |
| `POST /api/dvr/rules`, `PUT`/`DELETE /api/dvr/rules/<id>` | Add a rule (`{kind: "series", seriesId, newOnly, channel, keep}` or `{kind: "time", channel, title, start, minutes, repeat}` or `{kind: "keyword", title, sportsOnly}`, each with an optional `priority` 0–2; any may add `before`, `after`), change one, or remove one and its planned recordings |
| `POST /api/dvr/jobs/<id>/cancel`, `/retry`, `/position` | Stop or skip a recording, convert a failed one again, remember where playback stopped (`{position, profile}`) |
| `DELETE /api/dvr/jobs/<id>` | Delete a recording and its file |
| `GET /api/live/captions?session=` | AI captions of the live channel being watched: the newest lines, or a note |
| `GET /api/dvr/said?q=` | Caption lines of saved recordings containing the words (3 to 100 letters) |
| `GET /api/dvr/folders?path=` | Folders inside the recordings folder, with how many videos each holds |
| `POST /api/dvr/folders` | `{tv, movies}`: where finished recordings go, inside the recordings folder |
| `POST /api/dvr/settings` | `{format, cutAds, keepOriginal, padBefore, padAfter, lowSpaceGB, cleanLow, cleanWatched}` |
| `GET`/`POST /api/tuner/scan` | Scan progress `{scanning, progress, found}`; start with `{source: "Antenna" or "Cable"}` or stop with `{source: "abort"}` |
| `GET /api/guide/logos` | Channel logos from the guide |
| `POST /api/dvr/folder` | When recording is off: record in a mounted folder SignalHop found (`{path}`), then restart |
| `GET /api/outside`, `POST /api/outside/library`, `POST /api/outside/alerts` | Library refresh and alert settings (`{kind, url, key}`; `{url, clear, failed, missed, lowSpace, saved}`); a blank key or address keeps the saved one |
| `POST /api/outside/library/test`, `POST /api/outside/alerts/test` | Check the media server, send a test alert |
| `GET /api/iptv`, `POST /api/iptv` | Links for other apps (`{on, renew}`) |
| `GET /iptv/<key>/channels.m3u`, `/guide.xml`, `/watch/<channel>` | Channel list, guide and streams for other apps; no sign-in, the key is checked instead |
| `POST /api/cast` | `{session}`: a 12-hour link to that stream for a TV, under `/cast/<token>/` (no sign-in) |
| `GET /tv` | TV remote mode |
| `GET /api/guide/search?kind=` | Shows of one kind (`Movies`, `Sports`, `News` or `Kids`) in the next two days |
| `GET /api/score?channel=` | The score of the game on that channel now, from ESPN's public scoreboard (cached 30 seconds), and `break`: whether the channel seems to be in an ad break |
| `GET /api/cast?channel=` | Cast of the show on that channel now (TVmaze or Wikidata, kept a day) |
| `GET /api/cast/person?source=&id=` | What else a cast member has been in |
| `GET /api/stats?session=` | Stats for nerds: the broadcast's video and sound, quality, GPU, bytes read from the tuner |
| `GET`/`POST /api/reminders` | Upcoming reminders; add `{channel, start}` or remove (`remove: true`) |
| `GET`/`POST /api/display` | Household display choices: `{tvText, ccSize, ccBack, score, warmNext}` |
| `GET`/`POST /api/profiles` | People and their favorites and hidden channels; `{name, favs, hidden}` or `{name, remove}` |
| `GET`/`POST /api/lock` | Channel PIN lock: `{pin, newPin, channels, off}`; once a PIN is set, changes need it |
| `POST /api/ready` | `{channel, quality}`: keep that channel ready on a free tuner, when turned on |
| `GET /api/signal/history?channel=` | That channel's daily signal over the last 60 days |
| `GET /api/dvr/jobs/<id>/download[?size=small][&ticket=]` | A finished recording as is, or a 480p MP4 copy made while it downloads; a locked channel's needs a ticket |
| `POST /api/dvr/jobs/<id>/ticket` | `{pin}`: a download ticket for that recording, valid for 12 hours, so the PIN is never part of an address |

SignalHop uses one tuner per channel and shares it: viewers, recordings and Plex streams of
the same channel all read one connection to the tuner. So with a Duo, any number of people
can watch two different channels at once; a third channel gets "all tuners are busy".
Other devices using the tuner directly (a TV, the HDHomeRun app, another DVR) each take a
tuner of their own and cannot share SignalHop's.

## Releasing

Dependabot watches the Go modules, the Docker base images and the GitHub Actions, and
opens a pull request only for a known security hole (ordinary updates are off in
`.github/dependabot.yml`). Merging it and releasing stay manual. hls.js and whisper.cpp are
pinned by checksum in the `Dockerfile`; Alpine packages such as ffmpeg come with each
release build.

Push a version tag to build and publish the image:

```bash
git tag v1.2.3
```

```bash
git push origin v1.2.3
```

Attach the LG TV app to the GitHub release: `webos/build-ipk.sh 1.2.3 dist` builds
`dist/signalhop_1.2.3_all.ipk` (needs only `sh`, `tar` and `gzip`). Keep that file name:
the TV setup script downloads it by name for the running version.

The workflow runs `go vet` and the tests first and publishes nothing if they fail. Pull
requests run the same checks and image build without publishing.
If the package ever shows as private on the repository's **Packages** page, set it to
public in the package's settings so others (and TrueNAS) can pull it without signing in.

## Development

```bash
go test ./...
```

```bash
mkdir -p config-tmp && HLS_DIR=./hls-tmp CONFIG_DIR=./config-tmp go run .
```

The page loads `web/vendor/hls.min.js`; the Docker build downloads it (checksum-pinned).
For local runs, place the same file there by hand. Without it, only Safari can play.
The main page is put together at start-up from `web/index.html` and the dialogs in
`web/parts/` (`page.go`); a missing part stops start-up.
Colors and fonts live in `web/themes/` (see the README there).

## License

MIT, see [LICENSE](LICENSE). The bundled player library, hls.js, is Apache-2.0 licensed and is downloaded at build time.
