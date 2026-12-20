#!/bin/bash
set -e
cd "$(dirname "$0")"
mkdir -p /userdata/system/pixelbeam /userdata/roms/ports
cp pixelbeam /userdata/system/pixelbeam/pixelbeam
cp launch.sh /userdata/roms/ports/PixelBeam.sh
chmod +x /userdata/system/pixelbeam/pixelbeam /userdata/roms/ports/PixelBeam.sh
