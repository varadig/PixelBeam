#!/bin/sh
# HELP: PixelBeam
# ICON: pixelbeam
# GRID: PixelBeam

. /opt/muos/script/var/func.sh

echo app >/tmp/act_go
SET_VAR "system" "foreground_process" "pixelbeam"

cd "$(GET_VAR "device" "storage/rom/mount")/MUOS/application/PixelBeam" || exit
mkdir -p data
./pixelbeam >data/pixelbeam.log 2>&1
