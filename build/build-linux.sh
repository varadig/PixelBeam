#!/bin/sh
# Linux desktop -> dist/pixelbeam-linux-<arch>
set -e
. "$(dirname "$0")/common.sh"
build "dist/pixelbeam-linux-${1:-amd64}" linux "${1:-amd64}"
