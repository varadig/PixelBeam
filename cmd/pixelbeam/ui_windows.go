//go:build !sim

package main

import "pixelbeam/internal/platform"

func prepareUI(*flags) error { return nil }

func runUI(p *platform.Platform, f flags) error { return runWindow(p, f) }
