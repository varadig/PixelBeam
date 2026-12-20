//go:build !sim && !linux && !windows

package main

import (
	"errors"

	"pixelbeam/internal/platform"
)

var errNoUI = errors.New("give a mode: --detect, --scan, --serve or --get (on this system the interface needs the -tags sim build)")

func prepareUI(*flags) error { return errNoUI }

func runUI(*platform.Platform, flags) error { return errNoUI }
