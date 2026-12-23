# Open PixelBeam in place of EmulationStation. A game that is running is left alone.
pgrep -x emulationstation >/dev/null || exit 3
pgrep -f 'runcommand|retroarch' >/dev/null && exit 3
LAUNCH="$HOME/RetroPie/roms/ports/PixelBeam.sh"
[ -x "$LAUNCH" ] || exit 3
# The menu is brought back when the program ends.
nohup setsid sh -c '
    pkill -f emulationstation.sh
    pkill -x emulationstation
    while pgrep -x emulationstation >/dev/null; do sleep 0.2; done
    "$1"
    exec emulationstation --no-splash
' sh "$LAUNCH" >/dev/null 2>&1 &
