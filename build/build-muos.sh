#!/bin/sh
# Anbernic (muOS) -> dist/pixelbeam-arm64
set -e
. "$(dirname "$0")/common.sh"
build dist/pixelbeam-arm64 linux arm64
