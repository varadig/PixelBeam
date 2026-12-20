//go:build sim || windows || (linux && (amd64 || 386))

package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"slices"

	"pixelbeam/internal/config"
	"pixelbeam/internal/core"
	"pixelbeam/internal/detect"
	"pixelbeam/internal/platform"
	"pixelbeam/internal/ui"
	"pixelbeam/internal/ui/window"
)

// A PC may have no ROM folder yet, and the user needs a config.json to edit.
func prepareDesktop(p *platform.Platform) {
	if len(p.RomRoots) == 0 && len(p.Config.RomRoots) == 0 {
		dir := platform.Expand(detect.Env{Facts: p.Facts, Live: true}, "~/PixelBeam/roms")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			fmt.Fprintln(os.Stderr, "ROM folder:", err)
		} else {
			p.RomRoots = []string{dir}
			p.Warnings = slices.DeleteFunc(p.Warnings, func(w string) bool { return w == platform.NoRomFolder })
		}
	}
	if _, err := os.Stat(filepath.Join(p.DataDir, "config.json")); errors.Is(err, fs.ErrNotExist) {
		if err := config.Save(p.DataDir, p.Config); err != nil {
			fmt.Fprintln(os.Stderr, "config.json:", err)
		}
	}
}

func runWindow(p *platform.Platform, f flags) error {
	if f.platform == "" && f.facts == "" {
		prepareDesktop(p)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	app := ui.New(ctx, nil)
	app.Version = version
	o := coreOptions(f)
	o.Decide = app.Decide
	o.Accept, o.AcceptSaves = app.Accept, app.AcceptSaves
	c, err := core.New(p, o)
	if err != nil {
		return err
	}
	app.SetBackend(c)
	failed := c.Start(ctx)
	defer c.Close()
	if f.peer != "" {
		if _, err := c.AddPeer(ctx, f.peer); err != nil {
			fmt.Fprintln(os.Stderr, "manual peer:", err)
		}
	}
	return window.Run(ctx, app, failed, f.screenshot, f.fullscreen)
}
