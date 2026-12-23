#!/bin/sh
CONFIG="/opt/retropie/configs/$PLAY_FOLDER/retroarch.cfg"
[ -f "$CONFIG" ] || CONFIG=/opt/retropie/configs/all/retroarch.cfg

# A frame may have to be computed several times, and a Wi-Fi chip that sleeps
# between the packets adds delays of tens of milliseconds. Both are put back.
GOV=/sys/devices/system/cpu/cpu0/cpufreq/scaling_governor
BEFORE=$(cat "$GOV" 2>/dev/null)
setgov() { echo "$1" | sudo -n tee /sys/devices/system/cpu/cpu*/cpufreq/scaling_governor >/dev/null 2>&1; }
[ -n "$BEFORE" ] && setgov performance

IW=$(command -v iw || echo /sbin/iw)
IFACE=$("$IW" dev 2>/dev/null | awk '$1 == "Interface" { print $2; exit }')
SAVING=
if [ -n "$IFACE" ] && [ "$("$IW" dev "$IFACE" get power_save 2>/dev/null | awk '{ print $3 }')" = on ]; then
    SAVING=1
    sudo -n "$IW" dev "$IFACE" set power_save off 2>/dev/null
fi

/opt/retropie/emulators/retroarch/bin/retroarch -v -L "$PLAY_CORE" --config "$CONFIG" "$@" \
    --appendconfig "$PLAY_CONFIG" "$PLAY_ROM"
RC=$?

[ -n "$SAVING" ] && sudo -n "$IW" dev "$IFACE" set power_save on 2>/dev/null
[ -n "$BEFORE" ] && setgov "$BEFORE"
exit $RC
