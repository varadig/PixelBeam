#!/bin/sh
# Server (NAS, SBC) -> dist/pixelbeam-server-<arch>
set -e
. "$(dirname "$0")/common.sh"
arch=${1:-armv5}
case $arch in
    armv5) build dist/pixelbeam-server-armv5 linux arm 5 ./cmd/pixelbeam-server ;;
    arm64 | amd64 | 386) build "dist/pixelbeam-server-$arch" linux "$arch" "" ./cmd/pixelbeam-server ;;
    *) echo "unknown arch: $arch" >&2; exit 1 ;;
esac
