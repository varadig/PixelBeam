#!/bin/sh
# Installs for the current user, with a menu entry and icon.
set -e
cd "$(dirname "$0")"
data="${XDG_DATA_HOME:-$HOME/.local/share}"
bin="$HOME/.local/bin/pixelbeam"
install -D -m 755 pixelbeam "$bin"
install -D -m 644 pixelbeam.png "$data/icons/hicolor/256x256/apps/pixelbeam.png"
mkdir -p "$data/applications"
sed "s|^Exec=BIN|Exec=\"$bin\"|" pixelbeam.desktop >"$data/applications/pixelbeam.desktop"
