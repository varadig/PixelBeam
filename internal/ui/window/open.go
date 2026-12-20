//go:build sim || windows || (linux && (amd64 || 386))

package window

import (
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/hajimehoshi/ebiten/v2"
)

// opener is nil where there is no file manager to call, as on Batocera.
func opener() func(string) error {
	name := "explorer"
	if runtime.GOOS != "windows" {
		name = "xdg-open"
		if _, err := exec.LookPath(name); err != nil {
			return nil
		}
	}
	return func(dir string) error {
		cmd := exec.Command(name, filepath.FromSlash(dir))
		if err := cmd.Start(); err != nil {
			return err
		}
		// The exit code of explorer says nothing.
		go cmd.Wait()
		ebiten.SetFullscreen(false)
		return nil
	}
}
