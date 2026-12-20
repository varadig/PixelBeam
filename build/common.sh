# Sourced by the other scripts.
cd "$(dirname "$0")/.."
GO=$(command -v go || echo "$HOME/sdk/go/bin/go")

build() { # output goos goarch [goarm] [package]
    GOOS=$2 GOARCH=$3 GOARM=${4:-} CGO_ENABLED=0 "$GO" build -trimpath -ldflags="-s -w" -o "$1" "${5:-./cmd/pixelbeam}"
    echo "$1"
}
