//go:build sim || windows || (linux && (amd64 || 386))

package main

import (
	"os"
	"path/filepath"
	"testing"

	"pixelbeam/internal/detect"
	"pixelbeam/internal/platform"
	"pixelbeam/internal/profiles"
)

func TestPrepareDesktop(t *testing.T) {
	home := t.TempDir()
	p := &platform.Platform{
		Facts:   &detect.Facts{Home: home},
		OS:      profiles.OS{SystemFolders: map[string][]string{"md": {"megadrive", "genesis"}}},
		DataDir: filepath.Join(home, "data"),
	}
	prepareDesktop(p)
	roms := filepath.Join(home, "PixelBeam", "roms")
	for _, name := range []string{"nes", "snes", "megadrive", "gba"} {
		if info, err := os.Stat(filepath.Join(roms, name)); err != nil || !info.IsDir() {
			t.Fatal("missing", name)
		}
	}

	// A folder of the user's own choice stays as it is.
	other := t.TempDir()
	q := &platform.Platform{Facts: &detect.Facts{Home: t.TempDir()}, RomRoots: []string{other}, DataDir: filepath.Join(other, "data")}
	prepareDesktop(q)
	if entries, _ := os.ReadDir(other); len(entries) != 1 {
		t.Fatal("touched another folder:", len(entries))
	}
}
