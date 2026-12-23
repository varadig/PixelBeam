#!/bin/bash
set -e
cd "$(dirname "$0")"

# The program used to be called RetroGameShare: keep its identity and settings.
OLD="$HOME/.config/retrogameshare"
NEW="$HOME/.config/pixelbeam"
mkdir -p "$NEW"
if [ -d "$OLD" ]; then
    for f in config.json id; do
        if [ -f "$OLD/$f" ] && [ ! -f "$NEW/$f" ]; then
            cp "$OLD/$f" "$NEW/$f"
        fi
    done
    [ -d "$OLD/profiles" ] && [ ! -d "$NEW/profiles" ] && cp -r "$OLD/profiles" "$NEW/profiles"
    rm -f "$OLD/config.json" "$OLD/id" "$OLD/rgs.log"
    rmdir "$OLD" 2>/dev/null || echo "Left in place, it holds files of yours: $OLD"
fi
sudo rm -f /opt/retrogameshare/rgs
[ -d /opt/retrogameshare ] && { sudo rmdir /opt/retrogameshare 2>/dev/null || true; }
rm -f "$HOME/RetroPie/roms/ports/RetroGameShare.sh" "$HOME/.emulationstation/downloaded_images/ports/RetroGameShare.png"

# The service holds the binary and the ports.
if [ -x /opt/pixelbeam/pixelbeam ]; then /opt/pixelbeam/pixelbeam --daemon-stop || true; fi
sudo install -D -m 755 pixelbeam /opt/pixelbeam/pixelbeam
install -m 755 launch.sh "$HOME/RetroPie/roms/ports/PixelBeam.sh"
install -D -m 644 cover.png "$HOME/.emulationstation/downloaded_images/ports/PixelBeam.png"
python3 gamelist.py || echo "The cover could not be added to the game list; the program itself is installed."
/opt/pixelbeam/pixelbeam --daemon-start || true
