#!/bin/sh
# HELP: PixelBeam
# ICON: pixelbeam
# GRID: PixelBeam

. /opt/muos/script/var/func.sh

echo app >/tmp/act_go
SET_VAR "system" "foreground_process" "pixelbeam"

MUOS="$(GET_VAR "device" "storage/rom/mount")/MUOS"
cd "$MUOS/application/PixelBeam" || exit
# A .muxapp can only write into the application folder, so the artwork moves from here.
if [ -d art ]; then
    ART="$MUOS/info/catalogue/Application"
    mkdir -p "$ART/box" "$ART/grid"
    cp art/box.png "$ART/box/PixelBeam.png" && cp art/grid.png "$ART/grid/PixelBeam.png" && rm -r art
fi
mkdir -p data
./pixelbeam >data/pixelbeam.log 2>&1
