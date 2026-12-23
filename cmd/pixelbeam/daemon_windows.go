package main

import (
	"errors"
	"io"

	"pixelbeam/internal/platform"
)

func runDaemon(io.Writer, *platform.Platform, flags) error {
	return errors.New("the background service is not available on Windows")
}

func startDaemon(*platform.Platform, flags) error { return nil }

func stopDaemon(string) bool { return false }

func setBoot(*platform.Platform, bool) error { return nil }
