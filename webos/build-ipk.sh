#!/bin/sh
# Packages webos/app as an .ipk for LG webOS TVs (installed with Developer Mode or the
# Homebrew Channel). Needs only sh, tar, gzip and ar. Usage: webos/build-ipk.sh VERSION OUT_DIR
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
tar --owner=0 --group=0 -czf "$work/control.tar.gz" -C "$work/control" .
tar --owner=0 --group=0 -czf "$work/data.tar.gz" -C "$work/data" .
mkdir -p "$out"
rm -f "$out/signalhop_${version}_all.ipk"
(cd "$work" && ar rc "$out/signalhop_${version}_all.ipk" debian-binary control.tar.gz data.tar.gz)
echo "$out/signalhop_${version}_all.ipk"
