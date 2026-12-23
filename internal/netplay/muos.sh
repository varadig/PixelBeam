#!/bin/sh
# muOS's own launcher prepares the display and the controls but takes no extra
# arguments, so it finds this wrapper instead of the real program.
REAL=$(command -v retroarch) || exit 127
export REAL
mkdir "$PLAY_DIR/bin"
{
    printf '#!/bin/sh\nset -- "$@"'
    for a; do printf " '%s'" "$(printf %s "$a" | sed "s/'/'\\\\''/g")"; done
    cat <<'EOF'

# Only the last --appendconfig counts: join them.
config=$PLAY_CONFIG n=$#
while [ "$n" -gt 0 ]; do
    a=$1 n=$((n - 1))
    shift
    case $a in
        --appendconfig=*) config="${a#*=}|$config" ;;
        *) set -- "$@" "$a" ;;
    esac
done
exec "$REAL" "$@" --appendconfig="$config"
EOF
} >"$PLAY_DIR/bin/retroarch"
chmod +x "$PLAY_DIR/bin/retroarch"
PATH="$PLAY_DIR/bin:$PATH"
export PATH
# Set for applications; the launcher expects them unset.
unset SDL_GAMECONTROLLERCONFIG_FILE SDL_GAMECONTROLLERCONFIG

. /opt/muos/script/var/func.sh
GOVERNOR=$(GET_VAR "device" "cpu/governor")
BEFORE=$(cat "$GOVERNOR")
# A frame may have to be computed several times.
echo performance >"$GOVERNOR"

NAME=${PLAY_ROM##*/}
/opt/muos/script/launch/lr-general.sh "${NAME%.*}" "${PLAY_CORE##*/}" "$PLAY_ROM"
RC=$?

echo "$BEFORE" >"$GOVERNOR"
SET_VAR "system" "foreground_process" "pixelbeam"
exit $RC
