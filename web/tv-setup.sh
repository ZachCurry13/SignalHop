#!/bin/sh
# SignalHop setup for an LG TV with the Homebrew Channel, run on the TV over SSH:
#   curl -fsS http://SIGNALHOP-ADDRESS/tv-setup.sh | sh -s http://SIGNALHOP-ADDRESS
# Installs (or updates) the SignalHop app matching this SignalHop's version, saves the
# address into the app so it opens straight away, and opens it. Running it again is safe.
# SignalHop fills in VERSION when it serves this file.
set -eu
VERSION='@VERSION@'
ID=io.github.zachcurry13.signalhop
APPS=/media/developer/apps/usr/palm/applications

addr=${1:-}
addr=${addr%/}
case "$addr" in
  http://*|https://*) ;;
  *) echo "Give SignalHop's address after 'sh -s', for example http://192.168.1.20:8080"; exit 1 ;;
esac
# Only characters an address can have go any further.
case "${addr#*://}" in
  ''|*[!A-Za-z0-9.:-]*) echo "That address has characters an address cannot have (a path or spaces?)."; exit 1 ;;
esac
if [ "$VERSION" = "@""VERSION@" ] || ! printf '%s' "$VERSION" | grep -qx '[0-9]*\.[0-9]*\.[0-9]*'; then
  echo "This SignalHop is a test build with no matching LG app. Use a released version."; exit 1
fi
if [ "$(curl -fsS --max-time 10 "$addr/healthz" 2>/dev/null)" != ok ]; then
  echo "No SignalHop answers at $addr. Check the address, and that this TV is on the same network."; exit 1
fi

url="https://github.com/ZachCurry13/SignalHop/releases/download/v$VERSION/signalhop_${VERSION}_all.ipk"
tmp=/tmp/signalhop-setup.ipk
echo "Downloading the SignalHop app $VERSION..."
curl -fsSL --max-time 120 --max-filesize 5000000 -o "$tmp" "$url" || { echo "Download failed: $url"; exit 1; }
hash=$(sha256sum "$tmp" | cut -d' ' -f1)
rm -f "$tmp"

echo "Installing through the Homebrew Channel..."
log=/tmp/signalhop-setup.log
luna-send -i -f luna://org.webosbrew.hbchannel.service/install "{\"ipkUrl\":\"$url\",\"ipkHash\":\"$hash\"}" > "$log" 2>&1 &
pid=$!
result=""
n=0
while [ $n -lt 180 ]; do
  if grep -q '"finished": *true\|Finished' "$log"; then result=ok; break; fi
  if grep -q '"errorText"\|"returnValue": *false' "$log"; then result=failed; break; fi
  sleep 1
  n=$((n + 1))
done
kill "$pid" 2>/dev/null || true
if [ "$result" != ok ]; then
  echo "The install did not finish. What the Homebrew Channel said:"; cat "$log"; exit 1
fi
rm -f "$log"

if [ -d "$APPS/$ID" ]; then
  printf '%s\n' "$addr" > "$APPS/$ID/address.txt"
  echo "Saved the address $addr in the app."
else
  echo "Installed, but the app folder was not where expected; the app will ask for the address once."
fi

if [ -d "$APPS/org.webosbrew.inputhook" ]; then
  echo "To open SignalHop with the remote's TV button: open LG Input Hook, press the TV button to see its"
  echo "code, and set that button to launch the app $ID."
else
  echo "To open SignalHop with the remote's TV button, install LG Input Hook from the Homebrew Channel,"
  echo "then set the TV button to launch the app $ID."
fi
luna-send -n 1 luna://com.webos.applicationManager/launch "{\"id\":\"$ID\"}" > /dev/null 2>&1 || true
echo "Done: SignalHop is open on the TV."
