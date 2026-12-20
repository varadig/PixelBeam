#!/bin/sh
# Windows desktop -> dist/pixelbeam.exe
set -e
. "$(dirname "$0")/common.sh"
build dist/pixelbeam.exe windows "${1:-amd64}"
