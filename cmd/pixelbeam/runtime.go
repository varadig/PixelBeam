package main

import (
	"pixelbeam/internal/netplay"
	"pixelbeam/internal/platform"
)

// playRuntime is how to play together on this system, nil if not possible.
func playRuntime(p *platform.Platform) *netplay.Runtime {
	var r *netplay.Runtime
	if p.OS.ID == "windows" || p.OS.ID == "generic-linux" {
		r = netplay.FindRetroArch(p.Config.RetroArch)
	} else {
		r = netplay.ForOS(p.OS.ID)
	}
	if r != nil {
		r.Delay = p.Config.PlayDelay
	}
	return r
}
