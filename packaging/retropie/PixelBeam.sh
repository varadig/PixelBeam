#!/bin/bash
# The GamePi20 panel mirrors /dev/fb0 through fbcp.
if command -v fbcp >/dev/null && ! pgrep -x fbcp >/dev/null; then
    fbcp &
fi
mkdir -p "$HOME/.config/pixelbeam"
/opt/pixelbeam/pixelbeam >"$HOME/.config/pixelbeam/pixelbeam.log" 2>&1
