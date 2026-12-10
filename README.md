# SignalHop

A small, single-container web player for live over-the-air TV from an HDHomeRun
tuner (built for the two-tuner Duo). Open it in any desktop or phone browser on
your home network or over your VPN.

- Finds the HDHomeRun by itself: no address to look up (see **Finding the tuner**).
- Reads the channel list from the tuner's `lineup.json` (cached; **Refresh channels** reloads it).
- Shows how many tuners are in use (`/api/status`, from the tuner's `status.json`).
- Converts the tuner's MPEG-2/AC3 broadcast to browser-friendly H.264/AAC HLS with `ffmpeg`.
- Two quality choices: **High** (original resolution, deinterlaced) and **Mobile** (720p, about 3 Mbps).
- Video chunks are written to RAM (`tmpfs`), never to disk.
- Frees a tuner as soon as a viewer switches channel, closes the page, or stops fetching
  video for 15 seconds.

## Security: home network only

SignalHop is built for a trusted home network. Do not expose its port to the internet.
For access away from home, connect through a VPN (such as WireGuard) or put it behind an
HTTPS reverse proxy that has its own sign-in.

Optional built-in sign-in: set **both** `SIGNALHOP_USERNAME` and `SIGNALHOP_PASSWORD`.
They are applied at every start. Without them SignalHop runs with no sign-in and says so in
its log. Sign-ins are kept in memory, so restarting the container signs everyone out.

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

## Settings

All settings are optional.

| Variable | Default | Meaning |
|----------|---------|---------|
| `HDHR_IP` | unset | Use this tuner address and skip discovery; the page then cannot change it |
| `PORT` | `8080` | Port the web page is served on |
| `HLS_DIR` | `/tmp/hls` | Where video chunks are written; mount it as `tmpfs` |
| `CONFIG_DIR` | `/config` | Where a tuner picked in the page is remembered |
| `SIGNALHOP_USERNAME` / `SIGNALHOP_PASSWORD` | unset | Turn on sign-in when both are set |

### Storage

- `/tmp/hls` (RAM, `tmpfs`): live video chunks. Nothing in it is worth keeping.
- `/config` (optional host folder): holds `settings.json` with the tuner picked in the
  page. Without it, SignalHop finds the tuner again at every start, and a tuner picked in
  the page is forgotten on restart. A damaged `settings.json` is never overwritten; the
  log says so, and deleting the file fixes it.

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

Each version tag (`v1.2.3`) pushed to this repository builds and publishes an x86-64
image to GitHub Container Registry, as `ghcr.io/<owner>/signalhop:1.2.3` (also `1.2`
and `latest`), where `<owner>` is the repository owner in lowercase. See the
repository's **Packages** section for the exact name and tags. To use it instead of
building, replace `build: .` and `image:` in `docker-compose.yml` with that image.

The container never updates itself. To update, pull a newer version tag. Pin an exact
version (such as `1.2.3`) rather than `latest`; TrueNAS may not re-pull a `latest` tag.

`/healthz` answers `ok` for health checks and needs no sign-in.

## Network checklist

1. **Fixed address for the tuner (recommended):** give it a DHCP reservation in your router,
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
| `GET /api/status` | `{inUse, total}` tuner counts |
| `POST /api/play` | `{session, channel, quality}`: stops the old stream of this viewer, starts ffmpeg, waits for the first chunk |
| `POST /api/stop` | `{session}`: stops a stream (sent when the page closes) |
| `GET /api/tuner` | Tuner in use and tuners found |
| `POST /api/tuner/search` | Search the network again |
| `POST /api/tuner` | `{host}`: switch to the tuner at that address (refused when `HDHR_IP` is set) |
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

The workflow runs `go vet` and the tests first and publishes nothing if they fail.
If the package ever shows as private on the repository's **Packages** page, set it to
public in the package's settings so others (and TrueNAS) can pull it without signing in.

## Development

```bash
go test ./...
```

```bash
HLS_DIR=./hls-tmp CONFIG_DIR=./config-tmp go run .
```

The page loads `web/vendor/hls.min.js`; the Docker build downloads it (checksum-pinned).
For local runs, place the same file there yourself. Without it, only Safari can play.
Colors and fonts live in `web/themes/` (see the README there).

## License

MIT, see [LICENSE](LICENSE). The bundled player library, hls.js, is Apache-2.0 licensed and is downloaded at build time.
