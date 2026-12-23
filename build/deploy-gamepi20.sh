#!/bin/sh
# Build, upload and install; --remove uninstalls. Usage: sh build/deploy-gamepi20.sh [--remove] [address]
set -e
. "$(dirname "$0")/common.sh"
. build/deploy-common.sh

remove=
if [ "${1:-}" = --remove ]; then remove=1; shift; fi
target="pi@${1:-gamepi20.local}"
if [ -n "$remove" ]; then
    ssh -t "$target" 'if [ -x /opt/pixelbeam/pixelbeam ]; then /opt/pixelbeam/pixelbeam --daemon-stop; fi; sed -i "/# pixelbeam\$/d" /opt/retropie/configs/all/autostart.sh; sudo rm -f /opt/pixelbeam/pixelbeam && rm -f "$HOME/RetroPie/roms/ports/PixelBeam.sh" "$HOME/.emulationstation/downloaded_images/ports/PixelBeam.png"'
    exit
fi

sh build/build-gamepi20.sh
stage gamepi
cp dist/pixelbeam-armv6 "$STAGE/pixelbeam"
text packaging/retropie/PixelBeam.sh launch.sh
text packaging/retropie/install.sh install.sh
text packaging/retropie/gamelist.py gamelist.py
cp packaging/art/cover.png "$STAGE/"
install_on "$target" gamepi
echo "Restart EmulationStation, then: Ports -> PixelBeam."
