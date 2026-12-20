#!/bin/bash
# The GamePi20 panel mirrors /dev/fb0 through fbcp.
if command -v fbcp >/dev/null && ! pgrep -x fbcp >/dev/null; then
    fbcp &
fi
mkdir -p "$HOME/.config/pixelbeam"
# RetroPie-Setup keeps this script next to the binary; install.sh does not.
BIN="$(dirname "$(readlink -f "$0")")/pixelbeam"
[ -x "$BIN" ] || BIN=/opt/pixelbeam/pixelbeam
"$BIN" --fullscreen >"$HOME/.config/pixelbeam/pixelbeam.log" 2>&1
