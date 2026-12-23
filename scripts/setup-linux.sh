#!/bin/sh
# Prepares a Linux machine to build PixelBeam: the tools it needs, Go, and the
# checkout of the project. Copy this file to the machine and run it there:
#
#   sh setup-linux.sh [-b branch] [-r repository] [-d folder] [-g go-version] [-t] [-n]
#
#   -b  branch to check out (default: the one the repository starts on)
#   -r  repository to clone (default: https://github.com/varadig/PixelBeam.git)
#   -d  folder of the checkout (default: ~/Develop/PixelBeam)
#   -g  Go version, such as 1.25.5 (default: the latest stable one)
#   -t  run the tests after building
#   -n  only say what would be done
#
# Go goes to ~/sdk/go, where the build scripts of the project look for it. It can
# be run again: what is there already is kept or brought up to date.
set -eu

REPO=https://github.com/varadig/PixelBeam.git
BRANCH=
DIR="$HOME/Develop/PixelBeam"
GOVER=
TEST=
DRY=

while getopts b:r:d:g:tn opt; do
    case $opt in
        b) BRANCH=$OPTARG ;;
        r) REPO=$OPTARG ;;
        d) DIR=$OPTARG ;;
        g) GOVER=${OPTARG#go} ;;
        t) TEST=1 ;;
        n) DRY=1 ;;
        *) sed -n '2,15p' "$0"; exit 2 ;;
    esac
done

say() { printf '\n== %s\n' "$*"; }
run() {
    if [ -n "$DRY" ]; then printf '+ %s\n' "$*"; else "$@"; fi
}
have() { command -v "$1" >/dev/null 2>&1; }

[ "$(uname -s)" = Linux ] || { echo "This is for Linux."; exit 1; }

SUDO=
if [ "$(id -u)" -ne 0 ] && have sudo; then SUDO=sudo; fi

# --- tools: git to fetch the project, curl and tar to fetch Go ---------------
say "Tools"
missing=
for t in git curl tar; do have "$t" || missing="$missing $t"; done
if [ -n "$missing" ]; then
    echo "Missing:$missing"
    if have apt-get; then
        run $SUDO apt-get update
        run $SUDO apt-get install -y git curl tar ca-certificates
    elif have dnf; then
        run $SUDO dnf install -y git curl tar ca-certificates
    elif have yum; then
        run $SUDO yum install -y git curl tar ca-certificates
    elif have pacman; then
        run $SUDO pacman -S --needed --noconfirm git curl tar ca-certificates
    elif have zypper; then
        run $SUDO zypper --non-interactive install git curl tar ca-certificates
    elif have apk; then
        run $SUDO apk add git curl tar ca-certificates
    else
        echo "Install$missing with your package manager, then run this again."
        exit 1
    fi
else
    echo "git, curl and tar are there."
fi

# --- Go ----------------------------------------------------------------------
say "Go"
case "$(uname -m)" in
    x86_64 | amd64) ARCH=amd64 ;;
    aarch64 | arm64) ARCH=arm64 ;;
    armv7l | armv6l) ARCH=armv6l ;;
    i386 | i686) ARCH=386 ;;
    riscv64) ARCH=riscv64 ;;
    *) echo "No Go download for $(uname -m)."; exit 1 ;;
esac

if [ -z "$GOVER" ]; then
    GOVER=$(curl -fsSL 'https://go.dev/VERSION?m=text' | sed -n '1s/^go//p') || true
    [ -n "$GOVER" ] || { echo "Cannot tell the latest Go version: use -g."; exit 1; }
fi

GOROOT="$HOME/sdk/go"
HAVE=
[ -x "$GOROOT/bin/go" ] && HAVE=$("$GOROOT/bin/go" env GOVERSION 2>/dev/null | sed 's/^go//') || true
if [ "$HAVE" = "$GOVER" ]; then
    echo "Go $GOVER is installed in $GOROOT."
else
    FILE="go$GOVER.linux-$ARCH.tar.gz"
    TMP=$(mktemp -d)
    trap 'rm -rf "$TMP"' EXIT
    echo "Downloading $FILE (${HAVE:+replaces $HAVE})"
    run curl -fL --progress-bar -o "$TMP/$FILE" "https://dl.google.com/go/$FILE"
    if [ -z "$DRY" ]; then
        # The checksum comes from the same site; a broken download is caught.
        want=$(curl -fsSL "https://dl.google.com/go/$FILE.sha256" | cut -d' ' -f1) ||
            { echo "Cannot fetch the checksum of $FILE."; exit 1; }
        have_sum=$(sha256sum "$TMP/$FILE" | cut -d' ' -f1)
        [ "$want" = "$have_sum" ] || { echo "Checksum of $FILE does not match."; exit 1; }
    fi
    run mkdir -p "$HOME/sdk"
    # An older Go is replaced as the Go instructions say: a tree of its own.
    if [ -f "$GOROOT/VERSION" ]; then run rm -rf "$GOROOT"; fi
    run tar -C "$HOME/sdk" -xzf "$TMP/$FILE"
fi

export PATH="$GOROOT/bin:$PATH"
PROFILE="$HOME/.profile"
if ! grep -qs 'sdk/go/bin' "$PROFILE"; then
    echo "Adding Go to the PATH in $PROFILE"
    if [ -z "$DRY" ]; then
        printf '\nexport PATH="$PATH:$HOME/sdk/go/bin"\n' >>"$PROFILE"
    fi
fi

# --- the checkout ------------------------------------------------------------
say "Project: $REPO"
if [ -d "$DIR/.git" ]; then
    echo "$DIR is there: bringing it up to date."
    run git -C "$DIR" fetch --all --prune
else
    run mkdir -p "$(dirname "$DIR")"
    run git clone "$REPO" "$DIR"
fi
if [ -n "$BRANCH" ]; then
    run git -C "$DIR" checkout "$BRANCH"
fi
# Only a clean fast-forward: local work is never touched.
run git -C "$DIR" pull --ff-only || echo "Not updated (local changes, or the branch is not tracked)."

# --- build -------------------------------------------------------------------
say "Build"
if [ -n "$DRY" ]; then
    echo "+ cd $DIR && go build ./... && sh build/build-linux.sh <arch>"
else
    cd "$DIR"
    # The program is built without cgo, as in the releases: no C libraries needed.
    export CGO_ENABLED=0
    go version
    go build ./cmd/... ./internal/...
    case "$ARCH" in armv6l) GOARCH_NAME=arm ;; *) GOARCH_NAME=$ARCH ;; esac
    sh build/build-linux.sh "$GOARCH_NAME"
    BIN="$DIR/dist/pixelbeam-linux-$GOARCH_NAME"
    "$BIN" --detect >/dev/null
    echo "Built: $BIN"
    if [ -n "$TEST" ]; then
        say "Tests"
        go test ./cmd/... ./internal/...
    fi
fi

cat <<EOF

Done. In a new shell, or after: export PATH="\$PATH:\$HOME/sdk/go/bin"

  cd $DIR
  CGO_ENABLED=0 go test ./cmd/... ./internal/...   # the tests
  sh build/build-linux.sh amd64    # the program, in dist/
  dist/pixelbeam-linux-<arch>      # run it (needs a desktop; --serve works without)

For playing together, RetroArch and its cores are needed on this machine: see
"Play together" in the README.
EOF
