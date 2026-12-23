# Open PixelBeam in place of muOS's menu. A game that is running is left alone.
. /opt/muos/script/var/func.sh
[ "$(GET_VAR system foreground_process)" = muxfrontend ] || exit 3
PID=$(pidof muxfrontend) || exit 3
echo "$PLAY_APPDIR" >"$APP_GO"
echo app >"$ACT_GO"
touch "$SAFE_QUIT"
kill -TERM $PID
