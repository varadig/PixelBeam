//go:build sim

package main

import (
	"fmt"

	"pixelbeam/internal/platform"
)

func prepareUI(f *flags) error {
	f.platform = "sim"
	// Two instances on one PC must not share an identity.
	if f.dataDir == "" && f.httpPort != 0 {
		f.dataDir = fmt.Sprintf("data/%d", f.httpPort)
	}
	return nil
}

func runUI(p *platform.Platform, f flags) error { return runWindow(p, f) }
