# Handoff

Where the project stands, for picking the work up again.

- Releases are Git tags; the release notes on GitHub say what each one changed.
- Release flow: branch, pull request, passing check, merge, tag, push the tag, then
  confirm the version tag and `latest` published the same image.
- Latest work: an audit of the whole app. It fixed faults in the server (recording, clips,
  tuner sharing, settings), the page and the TV app; the pull request lists them.

## Not yet proven on real devices

- The TV app on a real LG TV: the CC and color buttons, trying again after a dropped stream,
  and skipping, pausing and **Skip ad** inside a recording. Checked in a desktop browser only.
- The installed app's offline screen on a phone, over `https`. Checked in Firefox on a computer.
- Safari's own player (older iPhones and iPads): rewinding, and going on after a drop.
- Record from earlier, clips and Save to phone.
- Audio only with the phone screen off.
- Moving a recording into a library folder on another disk.
- Captions, intros, ad breaks and scores on real broadcasts.

## Worth knowing

- Broadcasts have 29.97 or 59.94 pictures a second, so a chunk is a little over a second long
  and hls.js then starts at the oldest chunk offered. Test clips with an even 30 hide faults
  in rewinding, captions and clip times.
- The service worker keeps the page from the second visit on, so test it with two.
- Look at a layout with show pictures, channel logos and about 40 channels, at phone, laptop
  and TV size (the TV app is 1920x1080). A small made-up guide without pictures hides faults.
- The page's scripts share one set of names; `TestScriptNamesOnce` fails when two use the same.
- The real guide, as of December 2026: one page covers a little over four hours; movies have a
  series ID too (`MV…`); movies from before 1970 have no air date; a newscast's air date is the
  day its series began. Check the guide, rules and file names against a saved copy of the real
  guide (kept out of the repo). Made-up shows had hidden faults in all three.

## Ideas, not started

- Notifications on a phone from SignalHop itself (Web Push), instead of only through ntfy.
- A bottom bar for "a new version is available", with page files at an address per version.
- A read-only key for programs that only look at status and logs.
- An optional setting to trust a reverse proxy's client address.
- **Who's in it** for recordings; 60 pictures a second for sports.
- A channel start without the short stall about a second after the first picture: wait for a
  second chunk before playing.
- Joining the part watched before **Record** with the recording, instead of a separate clip.
