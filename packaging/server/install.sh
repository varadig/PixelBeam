#!/bin/sh
# Installs pixelbeam-server as a service. Run as root; "install.sh remove" undoes it.
set -e
here=$(cd "$(dirname "$0")" && pwd)
bin=/usr/local/bin/pixelbeam-server
data=/etc/pixelbeam-server
unit=/etc/systemd/system/pixelbeam-server.service

[ "$(id -u)" = 0 ] || { echo "Run as root." >&2; exit 1; }

# S82: after the network, before the user scripts.
initd=/etc/init.d/S82pixelbeam
if [ -d /run/systemd/system ]; then kind=systemd
elif [ -x /sbin/openrc-run ]; then kind=openrc initd=/etc/init.d/pixelbeam-server
else kind=sysv
fi

stop() {
    case $kind in
        systemd) systemctl disable --now pixelbeam-server 2>/dev/null || true ;;
        openrc) rc-service pixelbeam-server stop 2>/dev/null || true
                rc-update del pixelbeam-server 2>/dev/null || true ;;
        sysv) if [ -x $initd ]; then $initd stop || true; fi
              if command -v update-rc.d >/dev/null 2>&1; then update-rc.d -f S82pixelbeam remove >/dev/null || true; fi ;;
    esac
}

if [ "$1" = remove ]; then
    stop
    rm -f $bin $unit $initd
    if [ $kind = systemd ]; then systemctl daemon-reload; fi
    echo "Removed. The settings are kept in $data."
    exit 0
fi

stop
mkdir -p /usr/local/bin $data
cp "$here/pixelbeam-server" $bin
chmod 755 $bin

case $kind in
systemd)
    cp "$here/pixelbeam-server.service" $unit
    systemctl daemon-reload
    systemctl enable --now pixelbeam-server ;;
openrc)
    cp "$here/openrc" $initd
    chmod 755 $initd
    rc-update add pixelbeam-server default
    rc-service pixelbeam-server start ;;
sysv)
    cp "$here/sysv" $initd
    chmod 755 $initd
    if command -v update-rc.d >/dev/null 2>&1; then update-rc.d S82pixelbeam defaults >/dev/null; fi
    $initd start ;;
esac

i=0
while [ ! -s $data/password ] && [ $i -lt 30 ]; do sleep 1; i=$((i + 1)); done
ip=$(ip route get 1.1.1.1 2>/dev/null | sed -n 's/.*src \([0-9.]*\).*/\1/p')
echo
echo "Web interface: http://${ip:-<this machine>}:47802/"
echo "User: admin   Password: $(cat $data/password)   (in $data/password)"

if command -v ufw >/dev/null 2>&1 && ufw status 2>/dev/null | grep -q "^Status: active"; then
    echo
    echo "The ufw firewall is on. To open PixelBeam to your network (adjust the subnet):"
    for p in "47800 proto udp" "47801 proto tcp" "47802 proto tcp"; do
        echo "  ufw allow from ${ip%.*}.0/24 to any port $p"
    done
fi
