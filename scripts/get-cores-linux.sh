#!/bin/sh
# Downloads the RetroArch cores PixelBeam plays together with. The RetroArch of
# many Linux distributions has its core downloader switched off; this takes the
# same files from the same place, the build server of libretro.
#
#   sh get-cores-linux.sh [-a] [-u] [-n] [-d folder] [core...]
#
#   -a  the arcade, Atari 2600 and older SNES cores too
#   -u  replace cores that are there already by the newest build
#   -n  only say what would be done
#   -d  folder (default: ~/.config/retroarch/cores, where PixelBeam looks)
#
# With names, such as "picodrive snes9x2010", only those are fetched.
set -eu

SERVER=${CORES_SERVER:-https://buildbot.libretro.com/nightly/linux}
DIR="$HOME/.config/retroarch/cores"
CORES="picodrive genesis_plus_gx snes9x2010 fceumm nestopia mednafen_pce_fast"
MORE="snes9x2005 snes9x2002 snes9x fbneo mame2003_plus mame2003 stella2014 stella"
UPDATE=
DRY=

while getopts aund: opt; do
    case $opt in
        a) CORES="$CORES $MORE" ;;
        u) UPDATE=1 ;;
        n) DRY=1 ;;
        d) DIR=$OPTARG ;;
        *) sed -n '2,14p' "$0"; exit 2 ;;
    esac
done
shift $((OPTIND - 1))
[ $# -eq 0 ] || CORES=$*

[ "$(uname -s)" = Linux ] || { echo "This is for Linux."; exit 1; }
for t in curl unzip; do
    command -v $t >/dev/null || { echo "Install $t first, for example: sudo apt install $t"; exit 1; }
done

# The architecture of the programs counts, not that of the kernel: a 32 bit
# system may run on a 64 bit kernel.
case "$(uname -m)-$(getconf LONG_BIT 2>/dev/null || echo 64)" in
    x86_64-64) ARCH=x86_64 ;;
    x86_64-32 | i?86-*) ARCH=x86 ;;
    aarch64-64) ARCH=aarch64 ;;
    *)
        echo "No current cores for $(uname -m): the 32 bit ARM builds on the server are from 2020."
        exit 1
        ;;
esac

TMP=$(mktemp -d)
trap 'rm -r "$TMP"' EXIT
URL="$SERVER/$ARCH/latest"
# Lines of: date, CRC-32 of the core itself, name of the archive.
curl -fsSL -o "$TMP/index" "$URL/.index-extended" || { echo "Cannot read $URL"; exit 1; }

echo "Cores for $ARCH -> $DIR"
[ -n "$DRY" ] || mkdir -p "$DIR"
failed=
for c in $CORES; do
    file="${c}_libretro.so"
    line=$(awk -v f="$file.zip" '$3 == f { print $1, $2; exit }' "$TMP/index")
    if [ -z "$line" ]; then
        echo "  $c: not on the server"
        failed=1
        continue
    fi
    date=${line% *} crc=${line#* }
    if [ -e "$DIR/$file" ] && [ -z "$UPDATE" ]; then
        echo "  $c: there already (-u replaces it)"
        continue
    fi
    if [ -n "$DRY" ]; then
        echo "  $c: would fetch the build of $date"
        continue
    fi
    if ! curl -fsSL -o "$TMP/$file.zip" "$URL/$file.zip"; then
        echo "  $c: download failed"
        failed=1
        continue
    fi
    # unzip checks the content against the CRC in the archive, and this checks
    # that one against the index.
    got=$(unzip -lv "$TMP/$file.zip" "$file" 2>/dev/null | awk -v f="$file" '$NF == f { print $(NF - 1) }')
    if [ "$got" != "$crc" ] || ! unzip -qo "$TMP/$file.zip" "$file" -d "$TMP"; then
        echo "  $c: damaged download, or the server is just being updated: try again"
        failed=1
        continue
    fi
    # Through a file beside it: a core that is in use must not be written into.
    cp "$TMP/$file" "$DIR/$file.new"
    chmod 644 "$DIR/$file.new"
    mv "$DIR/$file.new" "$DIR/$file"
    echo "  $c: build of $date"
    if command -v ldd >/dev/null; then
        ldd "$DIR/$file" 2>&1 | awk '/not found/ { print "    missing on this system: " $0 }'
    fi
done

PATH="$PATH:/usr/games:/usr/local/bin:$HOME/.local/bin"
if ! command -v retroarch >/dev/null; then
    echo
    echo "RetroArch itself was not found. Install the package of your distribution, for"
    echo "example: sudo apt install retroarch (PixelBeam does not use a Flatpak or Snap)."
fi
[ -z "$failed" ] || { echo; echo "Not every core could be fetched."; exit 1; }
