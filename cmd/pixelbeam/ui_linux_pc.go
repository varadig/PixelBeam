//go:build linux && !sim && (amd64 || 386)

package main

import (
	"os"

	"pixelbeam/internal/platform"
)

// On a console, such as RetroPie without X, draw on the framebuffer.
func runUI(p *platform.Platform, f flags) error {
	if os.Getenv("DISPLAY") != "" {
		return runWindow(p, f)
	}
	return runFramebuffer(p, f)
}
