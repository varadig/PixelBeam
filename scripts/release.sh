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

for t in "armv6 arm 6" "arm64 arm64" "amd64 amd64" "386 386"; do
    set -- $t
    build "retropie-$1" "$2" "$3"
    d="$OUT/pixelbeam-$V-retropie-$1"
    text packaging/retropie/PixelBeam.sh "$d/launch.sh"
    text packaging/retropie/install.sh "$d/install.sh"
    text packaging/retropie/gamelist.py "$d/gamelist.py"
    cp packaging/art/cover.png "$d/"
    pack "retropie-$1"
    # RetroPie-Setup downloads the latest release by a name without a version.
    cp "$d.tar.gz" "$OUT/pixelbeam-retropie-$1.tar.gz"
done

for a in amd64 386; do
    build "linux-$a" "$a"
    d="$OUT/pixelbeam-$V-linux-$a"
    text packaging/linux/install.sh "$d/install.sh"
    text packaging/linux/pixelbeam.desktop "$d/pixelbeam.desktop"
    cp packaging/art/box.png "$d/pixelbeam.png"
    pack "linux-$a"

    build "batocera-$a" "$a"
    d="$OUT/pixelbeam-$V-batocera-$a"
    text packaging/batocera/PixelBeam.sh "$d/launch.sh"
    text packaging/batocera/install.sh "$d/install.sh"
    pack "batocera-$a"

    app="$OUT/windows-$a/PixelBeam"
    mkdir -p "$app"
    GOOS=windows GOARCH=$a CGO_ENABLED=0 "$GO" build -trimpath \
        -ldflags="-s -w -X main.version=$V" -o "$app/pixelbeam.exe" ./cmd/pixelbeam
    "$GO" run ./tools/muxapp "$app" "$OUT/pixelbeam-$V-windows-$a.zip"
done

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

# The armv5 build also runs on newer 32-bit ARM.
for t in "armv5 arm 5" "arm64 arm64" "amd64 amd64" "386 386"; do
    set -- $t
    d="$OUT/pixelbeam-$V-server-$1"
    mkdir -p "$d"
    GOOS=linux GOARCH=$2 GOARM=$3 CGO_ENABLED=0 "$GO" build -trimpath \
        -ldflags="-s -w -X main.version=$V" -o "$d/pixelbeam-server" ./cmd/pixelbeam-server
    for f in install.sh pixelbeam-server.service openrc sysv; do
        text "packaging/server/$f" "$d/$f"
    done
    pack "server-$1"
done

(cd "$OUT" && sha256sum ./*.tar.gz ./*.muxapp ./*.zip >SHA256SUMS)
