//go:build linux && !sim && !amd64 && !386

package main

import "pixelbeam/internal/platform"

func runUI(p *platform.Platform, f flags) error { return runFramebuffer(p, f) }
