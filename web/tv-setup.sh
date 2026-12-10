#!/bin/sh
# SignalHop setup for an LG TV with the Homebrew Channel, run on the TV over SSH:
#   curl -fsS http://SIGNALHOP-ADDRESS/tv-setup.sh | sh -s http://SIGNALHOP-ADDRESS
# Installs (or updates) the SignalHop app matching this SignalHop's version, saves the
# address into the app so it opens straight away, leaves an updater that keeps the app
# matching SignalHop at each TV start, and opens it. Running it again is safe.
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

# The updater stays on the TV: the Homebrew Channel runs it at every TV start.
INIT=/var/lib/webosbrew/init.d
UPD=$INIT/50signalhop-update
mkdir -p "$INIT"
printf '%s\n' "$addr" > /var/lib/webosbrew/signalhop-address
cat > "$UPD" <<'UPDATER'
#!/bin/sh
# SignalHop LG app updater, written by SignalHop's tv-setup.sh. At each TV start
# (a Homebrew Channel startup script) it installs the LG app matching the version
# of the SignalHop it opens. From SignalHop it only reads that version number; the
# app comes from the SignalHop release page. Delete this file to stop it.
ID=io.github.zachcurry13.signalhop
APPS=/media/developer/apps/usr/palm/applications
CONF=/var/lib/webosbrew/signalhop-address

update() {
  addr=$(head -n 1 "$CONF" 2>/dev/null)
  case "$addr" in http://*|https://*) ;; *) echo "No SignalHop address saved."; return 1 ;; esac
  case "${addr#*://}" in ''|*[!A-Za-z0-9.:-]*) echo "The saved address is not valid."; return 1 ;; esac
  ver=$(curl -fsS --max-time 10 --max-filesize 20000 "$addr/tv-setup.sh" 2>/dev/null | sed -n "s/^VERSION='\([0-9]*\.[0-9]*\.[0-9]*\)'\$/\1/p")
  if [ -z "$ver" ]; then echo "SignalHop at $addr did not answer with a released version."; return 1; fi
  have=$(sed -n 's/.*"version": *"\([^"]*\)".*/\1/p' "$APPS/$ID/appinfo.json" 2>/dev/null)
  if [ "$ver" = "$have" ]; then echo "The SignalHop app $have matches."; return 0; fi

  url="https://github.com/ZachCurry13/SignalHop/releases/download/v$ver/signalhop_${ver}_all.ipk"
  tmp=/tmp/signalhop-update.ipk
  echo "Downloading the SignalHop app $ver..."
  curl -fsSL --max-time 120 --max-filesize 5000000 -o "$tmp" "$url" || { echo "Download failed: $url"; return 1; }
  hash=$(sha256sum "$tmp" | cut -d' ' -f1)
  rm -f "$tmp"
  echo "Installing through the Homebrew Channel..."
  log=/tmp/signalhop-install.log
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
  if [ "$result" != ok ]; then echo "The install did not finish. The Homebrew Channel said:"; cat "$log"; return 1; fi
  rm -f "$log"
  printf '%s\n' "$addr" > "$APPS/$ID/address.txt" 2>/dev/null || true
  have=$(sed -n 's/.*"version": *"\([^"]*\)".*/\1/p' "$APPS/$ID/appinfo.json" 2>/dev/null)
  if [ "$have" != "$ver" ]; then echo "Installed, but the app reports version '$have', not $ver."; return 1; fi
  echo "Installed the SignalHop app $ver."
}

if [ "${1:-}" = now ]; then update; exit $?; fi
# At TV start: in the background and after a pause, so a slow network never holds
# up the TV, and the Homebrew Channel never sees this script hang.
( sleep 45; date; update ) > /tmp/signalhop-update.log 2>&1 &
exit 0
UPDATER
chmod 755 "$UPD"

sh "$UPD" now || exit 1
echo "The app now updates itself when the TV starts, to match SignalHop. Delete $UPD to stop that."

if [ -d "$APPS/org.webosbrew.inputhook" ]; then
  echo "To open SignalHop with the remote's TV button: open LG Input Hook, press the TV button to see its"
  echo "code, and set that button to launch the app $ID."
else
  echo "To open SignalHop with the remote's TV button, install LG Input Hook from the Homebrew Channel,"
  echo "then set the TV button to launch the app $ID."
fi
luna-send -n 1 luna://com.webos.applicationManager/launch "{\"id\":\"$ID\"}" > /dev/null 2>&1 || true
echo "Done: SignalHop is open on the TV."
