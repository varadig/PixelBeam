#!/bin/sh
set -e
cd "$(dirname "$0")"
MUOS=/mnt/mmc/MUOS
APP=$MUOS/application/PixelBeam
ART=$MUOS/info/catalogue/Application
mkdir -p "$APP/data" "$APP/glyph" "$ART/box" "$ART/grid"

# The program used to be called RetroGameShare: keep its identity and settings.
OLD=$MUOS/application/RetroGameShare
if [ -d "$OLD" ]; then
    for f in config.json id; do
        if [ -f "$OLD/data/$f" ] && [ ! -f "$APP/data/$f" ]; then
            cp "$OLD/data/$f" "$APP/data/$f"
        fi
    done
    [ -d "$OLD/data/profiles" ] && [ ! -d "$APP/data/profiles" ] && cp -r "$OLD/data/profiles" "$APP/data/profiles"
    rm -f "$OLD/data/config.json" "$OLD/data/id" "$OLD/data/rgs.log" "$OLD/rgs" "$OLD/rgs.new" "$OLD/mux_launch.sh" \
        "$OLD/glyph/retrogameshare.png" "$OLD/glyph/640x480/retrogameshare.png"
    for d in "$OLD/glyph/640x480" "$OLD/glyph" "$OLD/data" "$OLD"; do
        rmdir "$d" 2>/dev/null || true
    done
    [ -d "$OLD" ] && echo "Left in place, it holds files of yours: $OLD"
fi
rm -f "$ART/box/RetroGameShare.png" "$ART/grid/RetroGameShare.png"

# The service holds the binary and the ports.
[ -x "$APP/pixelbeam" ] && { "$APP/pixelbeam" --daemon-stop || true; }
cp pixelbeam "$APP/pixelbeam.new"
mv "$APP/pixelbeam.new" "$APP/pixelbeam"
cp launch.sh "$APP/mux_launch.sh"
cp mux_launch.ini "$APP/mux_launch.ini"
chmod +x "$APP/pixelbeam" "$APP/mux_launch.sh"
cp glyph.png "$APP/glyph/pixelbeam.png"
cp box.png "$ART/box/PixelBeam.png"
cp grid.png "$ART/grid/PixelBeam.png"
"$APP/pixelbeam" --daemon-start || true
