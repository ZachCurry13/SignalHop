#!/bin/sh
# Packages webos/app as an .ipk for LG webOS TVs (installed with Developer Mode or the
# Homebrew Channel). Needs only sh, tar and gzip. Usage: webos/build-ipk.sh VERSION OUT_DIR
# The layout matches packages webOS installs: plain "ar" member names (no GNU "/"
# suffix), mode 100644, and tar paths without a leading "./".
set -eu
version=${1:?version, for example 1.8.0}
out=${2:?output folder}
id=io.github.zachcurry13.signalhop
here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/data/usr/palm/applications/$id" "$work/control"
cp "$here"/app/* "$work/data/usr/palm/applications/$id/"
sed -i "s/\"version\": \"[^\"]*\"/\"version\": \"$version\"/" "$work/data/usr/palm/applications/$id/appinfo.json"
sed -i "s/@APP_VERSION@/$version/" "$work/data/usr/palm/applications/$id/launch.js"
size=$(du -sk "$work/data" | cut -f1)
cat > "$work/control/control" <<CTRL
Package: $id
Version: $version
Section: misc
Priority: optional
Architecture: all
Installed-Size: $size
Maintainer: SignalHop
Description: SignalHop for LG TVs: opens SignalHop's TV page.
webOS-Package-Format-Version: 2
webOS-Packager-Version: x.y.x
CTRL
echo 2.0 > "$work/debian-binary"
tar --format=ustar --owner=0 --group=0 -czf "$work/control.tar.gz" -C "$work/control" control
tar --format=ustar --owner=0 --group=0 -czf "$work/data.tar.gz" -C "$work/data" usr
mkdir -p "$out"
ipk="$out/signalhop_${version}_all.ipk"
# ar archive by hand: GNU ar writes "name/", which the TV's installer refuses.
member() {
  printf '%-16s%-12s%-6s%-6s%-8s%-10s`\n' "$1" "$(date +%s)" 0 0 100644 "$(wc -c < "$work/$1" | tr -d ' ')"
  cat "$work/$1"
  [ $(( $(wc -c < "$work/$1") % 2 )) -eq 0 ] || printf '\n'
}
{ printf '!<arch>\n'; member debian-binary; member control.tar.gz; member data.tar.gz; } > "$ipk"
echo "$ipk"
