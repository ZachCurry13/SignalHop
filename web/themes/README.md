# Themes

Each file in this folder is one theme. A theme only sets the CSS variables below;
the stylesheets (`web/*.css`) and the pages use these names and never raw colors.

- `dark.css` is always loaded and is the default.
- `light.css` is loaded after it and wins when the device is set to light mode. The
  **Theme** choice in **⚙ Settings → Look and text** can pin Dark or Light in one browser
  (the sign-in page always follows the device, and the TV page is always dark). Its last
  lines give captions, hints and errors on the black picture light colors.

To add a theme, copy `dark.css`, change the values, and add a `<link>` for it in
`index.html` and `login.html`, an option in the Theme list (`web/parts/settings.html`), and
its name in `applyTheme` (`web/tuner.js`).

| Name | What it colors |
|------|----------------|
| `--page` | Page background behind everything |
| `--panel` | Top bar and channel list background |
| `--card` | Channel buttons, quality toggle, input fields |
| `--card-hover` | A channel button under the mouse |
| `--card-selected` | The channel now playing, the show on now in the guide, the best antenna spot |
| `--border` | Lines between areas and around cards |
| `--text` | Normal text |
| `--text-muted` | Secondary text: channel numbers, hints |
| `--main-button` | Main action buttons, the chosen quality, and links in notices |
| `--main-button-text` | Text on main buttons |
| `--toggle-off-text` | The quality option that is not chosen |
| `--badge-ok` | Tuner badge when all tuners are free |
| `--badge-busy` | Tuner badge when some tuners are in use |
| `--badge-full` | Tuner badge when every tuner is in use |
| `--badge-text` | Text on the tuner badge |
| `--signal-good` | Signal readings that are good (quality 80% and up); the quality line in the Antenna graph |
| `--signal-fair` | Signal readings that are usable but weak (60–79%) |
| `--signal-poor` | Signal readings that are poor, and "No lock" |
| `--meter-track` | Empty part of signal meters and bars; the strength line in the Antenna graph |
| `--recording` | The red recording dot, the Record button's outline, and shows set to record in the guide |
| `--star` | A favorite channel's star |
| `--warning` | Non-fatal notices (e.g. refresh failed, weak signal while watching) |
| `--error` | Errors (e.g. channel could not be tuned, wrong password) |
| `--video-backdrop` | Area behind the video |
| `--spinner` | Loading spinner while a channel starts |
| `--focus-ring` | Keyboard focus outline |
| `--font` | All text |
| `--font-numbers` | Channel numbers and the tuner count |

The app icon (`icons/icon.svg` and the PNGs made from it) is a picture with its own fixed
colors; it does not follow the theme. Regenerate the PNGs after changing it, for example
with `rsvg-convert -w 192 -h 192 icons/icon.svg -o icons/icon-192.png` (also 180 and 512).
