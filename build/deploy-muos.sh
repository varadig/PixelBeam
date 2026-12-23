#!/bin/sh
# Build, upload and install; --remove uninstalls. Usage: sh build/deploy-muos.sh [--remove] [address]
set -e
. "$(dirname "$0")/common.sh"
. build/deploy-common.sh

remove=
if [ "${1:-}" = --remove ]; then remove=1; shift; fi
target="root@${1:-muos.local}"
if [ -n "$remove" ]; then
    d=/mnt/mmc/MUOS/application/PixelBeam
    art=/mnt/mmc/MUOS/info/catalogue/Application
    ssh -t "$target" "$d/pixelbeam --daemon-stop; rm -f /mnt/mmc/MUOS/init/PixelBeam.sh $d/pixelbeam $d/mux_launch.sh $d/mux_launch.ini $d/glyph/pixelbeam.png $art/box/PixelBeam.png $art/grid/PixelBeam.png"
    exit
fi

sh build/build-muos.sh
stage anbernic
cp dist/pixelbeam-arm64 "$STAGE/pixelbeam"
text packaging/muos/mux_launch.sh launch.sh
text packaging/muos/mux_launch.ini mux_launch.ini
text packaging/muos/install.sh install.sh
cp packaging/art/glyph.png packaging/art/box.png packaging/art/grid.png "$STAGE/"
install_on "$target" anbernic
echo "Start it from: Applications -> PixelBeam."
