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
	"pixelbeam/internal/library"
	"pixelbeam/internal/platform"
	"pixelbeam/internal/ui"
	"pixelbeam/internal/ui/window"
)

// A PC may have no ROM folder yet, and the user needs a config.json to edit.
func prepareDesktop(p *platform.Platform) {
	own := platform.Expand(detect.Env{Facts: p.Facts, Live: true}, "~/PixelBeam/roms")
	if len(p.RomRoots) == 0 && len(p.Config.RomRoots) == 0 {
		if err := os.MkdirAll(own, 0o755); err != nil {
			fmt.Fprintln(os.Stderr, "ROM folder:", err)
		} else {
			p.RomRoots = []string{own}
			p.Warnings = slices.DeleteFunc(p.Warnings, func(w string) bool { return w == platform.NoRomFolder })
		}
	}
	// Our own folder gets one folder per system, to show where the games go; the
	// folders of other programs and of the user's choice are left as they are.
	if slices.ContainsFunc(p.RomRoots, func(r string) bool { return filepath.Clean(r) == filepath.Clean(own) }) {
		if err := library.CreateFolders(own, p.OS.SystemFolders); err != nil {
			fmt.Fprintln(os.Stderr, "system folders:", err)
		}
	}
	if _, err := os.Stat(filepath.Join(p.DataDir, "config.json")); errors.Is(err, fs.ErrNotExist) {
		if err := config.Save(p.DataDir, p.Config); err != nil {
			fmt.Fprintln(os.Stderr, "config.json:", err)
		}
	}
}

func runWindow(p *platform.Platform, f flags) (err error) {
	var app *ui.App
	// Runs last, when the display and the ports are free.
	defer func() {
		if err == nil && app != nil {
			err = play(playRuntime(p), app.Launch())
		}
	}()
	if f.platform == "" && f.facts == "" {
		prepareDesktop(p)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	app = ui.New(ctx, nil)
	app.Version = version
	o := coreOptions(f)
	o.Decide = app.Decide
	o.Accept, o.AcceptSaves = app.Accept, app.AcceptSaves
	o.Play, o.OnInvite = playRuntime(p), app.Invited
	o.Background = func(on bool) error { return setBoot(p, on) }
	c, err := core.New(p, o)
	if err != nil {
		return err
	}
	app.SetBackend(c)
	showNotice(app)
	failed := c.Start(ctx)
	defer c.Close()
	if f.peer != "" {
		if _, err := c.AddPeer(ctx, f.peer); err != nil {
			fmt.Fprintln(os.Stderr, "manual peer:", err)
		}
	}
	return window.Run(ctx, app, failed, f.screenshot, f.fullscreen)
}
