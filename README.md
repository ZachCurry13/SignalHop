# SignalHop

A small, single-container web player for live over-the-air TV from an HDHomeRun
tuner (built for the two-tuner Duo). It opens in any desktop or phone browser on the
home network or over a VPN.

- Finds the HDHomeRun by itself: no address to look up (see **Finding the tuner**).
- **Antenna screen** for aiming the antenna: live signal readings with peak marks, a
  2-minute graph and an optional tone, and a check of every station that gives each
  antenna spot an overall score and ranks the best spots.
- Signal pill for the channel being watched, a notice when the signal turns weak, and
  what each tuner is doing (another viewer's stream can be stopped to free a tuner).
- Favorites, hidden channels, search, what's on now and next, a 3-hour guide, and the
  last channel reopens.
- Captions (CC) and a choice of audio track (for example Spanish or described video).
- Type a channel number, keyboard and swipe channel changes, previous channel, sleep
  timer, picture-in-picture, full screen, and an icon for the phone home screen.
- Reconnects by itself when a stream drops, and offers Mobile quality when the
  connection is too slow for High.
- Dark and light themes.
- Converts the tuner's MPEG-2/AC3 broadcast to browser-friendly H.264/AAC HLS with `ffmpeg`,
  optionally on the GPU. **High** (original resolution, deinterlaced) or **Mobile** (720p, about 3 Mbps).
- Video chunks are written to RAM (`tmpfs`), never to disk.
- Frees a tuner as soon as a viewer switches channel, closes the page, or stops fetching
  video for 15 seconds.
- Images for x86-64 and 64-bit ARM.

## Security: home network only

SignalHop is built for a trusted home network. Do not expose its port to the internet.
For access away from home, connect through a VPN (such as WireGuard) or put it behind an
HTTPS reverse proxy that has its own sign-in.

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
nothing is found, SignalHop keeps trying every 30 seconds, and the **Tuner** button in the
page can search again or take an address typed in by hand. With more than one tuner, the
first one found is used, and the others are offered in the **Tuner** panel.

## Using it

- **Antenna:** opens a full-screen view made for standing at the antenna with a phone.
  Pick a station, then turn the antenna slowly. Quality matters more than strength: a very
  strong signal can still be poor. Aim for quality above 80% and errors (symbol quality) at
  100%. The white mark keeps the best reading, the graph shows the last 2 minutes, and
  **Tone** beeps higher as quality improves.
  **Check all stations** tunes one channel per station (about 3 to 5 seconds each) and shows
  how each changed since the last check. It also gives the spot an **overall** score: the
  average quality of all stations, with a station that doesn't lock counted as 0%, so
  losing a station pulls the score down. Each check can be named ("Attic, facing north"),
  and **Best spots** ranks all saved checks: try a spot, check, move, and check again.
  It uses one tuner and does not play video. Tapping the signal pill opens the same screen.
- **Channels:** tap the star to make a favorite. Right-click a channel (or press and hold on
  a phone) to hide it; **Show hidden channels** in the Tuner panel brings them back. The
  search box matches channel numbers, names and the show on now.
  Favorites, hidden channels, captions, theme, saved antenna spots and the last channel
  are kept in each browser.
- **Keys:** type a channel number (such as `5.1`; Enter jumps at once), Up/Down change
  channel, Backspace goes back to the previous channel, F full screen, C captions, M mute.
  On a phone, swipe left or right on the video. The **↩** button also goes back.
- **Sleep** stops playback and frees the tuner after 30, 60 or 90 minutes, or when the
  show ends (each tap moves to the next choice).
- **PiP** (picture-in-picture) appears where the browser supports it.
- **Guide** shows the next three hours on every channel; tapping a show plays its channel.
- **Tuner panel** shows what each tuner is doing: this browser, another SignalHop viewer
  (with a **Stop** button to free that tuner), or another app such as the HDHomeRun app or
  a DVR (which SignalHop cannot stop). It also has the **Theme** choice: follow the device,
  or always dark or light.
- **CC and Audio** buttons appear when the channel sends captions or has more than one
  audio track. Changing the audio track restarts the stream for a couple of seconds.
- **Notices:** a weak signal on the channel being watched (quality under 60%) links to the
  Antenna screen; repeated stalls on High offer Mobile; a dropped stream is restarted
  up to 3 times.
- **Now playing** and the **Guide** come from SiliconDust's guide service. To use it, SignalHop sends the
  tuner's own guide access code (`DeviceAuth`, read from the tuner) to `api.hdhomerun.com`,
  as the official HDHomeRun app does. If the service is unreachable, the lines just don't show.
- **Home screen:** use the browser's "Add to Home Screen". On iPhone it then opens full
  screen. Over plain `http`, Android adds a shortcut rather than a full app install.

## Hardware encoding (optional)

Software encoding is heavy: in testing, one High stream kept about one and a half desktop
CPU cores busy (a NAS CPU may need more). With an Intel or AMD GPU passed to the app, SignalHop can encode on the GPU instead. At start it looks for
`/dev/dri/renderD128` and runs a one-second test encode. Only if that works does a switch
appear in the Tuner panel; it is **off** until switched on. If a stream fails on the GPU,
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
| `SIGNALHOP_USERNAME` / `SIGNALHOP_PASSWORD` | unset | Turn on sign-in when both are set |

### Storage

- `/tmp/hls` (RAM, `tmpfs`): live video chunks. Nothing in it is worth keeping.
- `/config` (optional host folder): holds `settings.json` with the tuner picked in the
  page, the hardware-encoding switch, and hashes of current sign-ins. Without it,
  SignalHop finds the tuner again at every start, and these are forgotten on restart.
  A damaged `settings.json` is never overwritten; the log says so, and deleting the file
  fixes it.

## Run with Docker Compose

1. Build and start:

   ```bash
   docker compose up -d --build
   ```

2. Open `http://<docker-host>:8080`.

The image runs as UID/GID `1000:1000` by default. Any UID/GID works; set it with
`user:` in the compose file (TrueNAS uses `568:568`, the `apps` user). If `/tmp/hls` or
`/config` is not writable, SignalHop logs the folder and the UID/GID it runs as and keeps
running: without `/tmp/hls` playback fails, and without `/config` choices are not saved.

### Published image

Each version tag (`v1.2.3`) pushed to this repository builds and publishes an
image (x86-64 and 64-bit ARM) to GitHub Container Registry, as `ghcr.io/<owner>/signalhop:1.2.3` (also `1.2`
and `latest`), where `<owner>` is the repository owner in lowercase. See the
repository's **Packages** section for the exact name and tags. To use it instead of
building, replace `build: .` and `image:` in `docker-compose.yml` with that image.

The container never updates itself. To update, pull a newer version tag. Pin an exact
version (such as `1.2.3`) rather than `latest`; TrueNAS may not re-pull a `latest` tag.

`/healthz` answers `ok` for health checks and needs no sign-in.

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
| `GET /api/channels[?refresh=1]` | Channel list from the tuner (cached) |
| `GET /api/status[?keep=<session>][&me=<session>]` | Tuner counts and each tuner's channel, signal and user (`me`, `signalhop` or `other`); `keep` keeps an antenna session alive, `me` marks this viewer's tuner |
| `POST /api/play` | `{session, channel, quality, audio}`: stops this viewer's old stream and starts a new one. `quality` is `high`, `mobile` or `antenna` (holds the channel for signal readings, no video). Returns the audio tracks found |
| `POST /api/stop` | `{session}`: stops a stream (sent when the page closes) |
| `GET /api/tuner` | Tuner in use and tuners found |
| `POST /api/tuner/search` | Search the network again |
| `POST /api/tuner` | `{host}`: switch to the tuner at that address (refused when `HDHR_IP` is set) |
| `GET /api/guide` | Shows of the next three hours per channel (at least now and next) |
| `POST /api/tuner/stop` | `{stream}`: stop another SignalHop viewer's stream, by the tag `/api/status` gives |
| `GET`/`POST /api/encoder` | Hardware encoding: found, tested, on or off |
| `GET /hls/<session>/index.m3u8`, `seg*.ts` | The live stream; each request resets the 15-second idle timer |

Each viewer uses one tuner, so with a Duo two people (or tabs) can watch at once. A third
gets "both tuners may be busy". Recording software using the tuner counts too.

## Releasing

Push a version tag to build and publish the image:

```bash
git tag v1.2.3
```

```bash
git push origin v1.2.3
```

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
Colors and fonts live in `web/themes/` (see the README there).

## License

MIT, see [LICENSE](LICENSE). The bundled player library, hls.js, is Apache-2.0 licensed and is downloaded at build time.
