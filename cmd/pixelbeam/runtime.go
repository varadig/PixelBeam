package main

import (
	"pixelbeam/internal/netplay"
	"pixelbeam/internal/platform"
)

// playRuntime is how to play together on this system, nil if not possible.
func playRuntime(p *platform.Platform) *netplay.Runtime {
	if p.OS.ID == "windows" || p.OS.ID == "generic-linux" {
		return netplay.FindRetroArch(p.Config.RetroArch)
	}
	return netplay.ForOS(p.OS.ID)
}
