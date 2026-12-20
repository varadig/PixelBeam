#!/bin/sh
# Usage: sh scripts/release.sh 0.1.0  ->  dist/release/
set -e
cd "$(dirname "$0")/.."
V=${1:?version}
GO=$(command -v go || echo "$HOME/sdk/go/bin/go")
OUT=dist/release
mkdir -p "$OUT"

build() { # name goarch goarm
    d="$OUT/pixelbeam-$V-$1"
    mkdir -p "$d"
    GOOS=linux GOARCH=$2 GOARM=$3 CGO_ENABLED=0 "$GO" build -trimpath \
        -ldflags="-s -w -X main.version=$V" -o "$d/pixelbeam" ./cmd/pixelbeam
}
text() { tr -d '\r' <"$1" >"$2"; }
pack() {
    tar -czf "$OUT/pixelbeam-$V-$1.tar.gz" --mode=755 -C "$OUT" "pixelbeam-$V-$1"
}

build retropie-armv6 arm 6
d="$OUT/pixelbeam-$V-retropie-armv6"
text packaging/retropie/PixelBeam.sh "$d/launch.sh"
text packaging/retropie/install.sh "$d/install.sh"
text packaging/retropie/gamelist.py "$d/gamelist.py"
cp packaging/art/cover.png "$d/"
pack retropie-armv6
# RetroPie-Setup downloads the latest release by a name without a version.
cp "$d.tar.gz" "$OUT/pixelbeam-retropie-armv6.tar.gz"

build muos-arm64 arm64 ""
d="$OUT/pixelbeam-$V-muos-arm64"
text packaging/muos/mux_launch.sh "$d/launch.sh"
text packaging/muos/mux_launch.ini "$d/mux_launch.ini"
text packaging/muos/install.sh "$d/install.sh"
cp packaging/art/glyph.png packaging/art/box.png packaging/art/grid.png "$d/"
pack muos-arm64

app="$OUT/muxapp/PixelBeam"
mkdir -p "$app/glyph" "$app/art"
cp "$d/pixelbeam" "$d/mux_launch.ini" "$app/"
cp "$d/launch.sh" "$app/mux_launch.sh"
cp "$d/glyph.png" "$app/glyph/pixelbeam.png"
cp "$d/box.png" "$d/grid.png" "$app/art/"
"$GO" run ./tools/muxapp "$app" "$OUT/pixelbeam-$V-muos-arm64.muxapp"

(cd "$OUT" && sha256sum ./*.tar.gz ./*.muxapp >SHA256SUMS)
