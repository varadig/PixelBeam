#!/bin/sh
# All targets
set -e
. "$(dirname "$0")/common.sh"
for s in windows linux muos gamepi20 server; do sh "build/build-$s.sh"; done
