//go:build linux && !sim

package main

import (
	"context"
	"fmt"
	"image"
	"os"
	"os/signal"
	"syscall"
	"time"

	"pixelbeam/internal/core"
	"pixelbeam/internal/platform"
	"pixelbeam/internal/ui"
	"pixelbeam/internal/ui/fb"
	"pixelbeam/internal/ui/gfx"
	"pixelbeam/internal/ui/input"
)

const (
	frame   = time.Second / 30
	refresh = time.Second
)

func prepareUI(*flags) error { return nil }

func runFramebuffer(p *platform.Platform, f flags) (err error) {
	var app *ui.App
	// Runs last, when the display and the ports are free.
	defer func() {
		if err == nil && app != nil {
			err = play(playRuntime(p), app.Launch())
		}
	}()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()

	name := p.Config.Keymap
	if name == "auto" || name == "" {
		name = p.Device.Input.Keymap
	}
	device := p.Device.Display.FB
	if device == "" {
		device = "/dev/fb0"
	}
	display, err := fb.Open(device, image.Pt(gfx.Width, gfx.Height), (p.Device.Display.Rotation+p.Config.Rotation)%360)
	if err != nil {
		return err
	}
	defer display.Close()

	canvas := gfx.New()
	message := func(s string) {
		canvas.Fill(0, 0, gfx.Width, gfx.Height, gfx.Background)
		canvas.Text(12, 100, gfx.Width-24, 0, "PixelBeam", gfx.Bold, gfx.Accent)
		canvas.Text(12, 122, gfx.Width-24, 0, s, gfx.Small, gfx.Foreground)
		display.Show(canvas.RGBA)
		display.Refresh()
	}
	// Without this an error would just look like the app closing at once.
	fail := func(err error) error {
		message(err.Error())
		select {
		case <-ctx.Done():
		case <-time.After(8 * time.Second):
		}
		return err
	}

	started := time.Now()
	canvas.Picture(ui.SplashImage())
	display.Show(canvas.RGBA)
	display.Refresh()

	reader, err := input.Open(name, p.Config.CustomKeymap)
	if err != nil {
		return fail(err)
	}
	defer reader.Close()
	app = ui.New(ctx, nil)
	app.Splash(started.Add(ui.SplashTime))
	app.RawPresses, app.Version = reader.Presses, version
	o := coreOptions(f)
	o.Decide = app.Decide
	o.Accept, o.AcceptSaves = app.Accept, app.AcceptSaves
	o.Play, o.OnInvite = playRuntime(p), app.Invited
	o.Background = func(on bool) error { return setBoot(p, on) }
	c, err := core.New(p, o)
	if err != nil {
		return fail(err)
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
	reader.Held() // drop what was pressed while loading

	tick := time.NewTicker(frame)
	defer tick.Stop()
	var refreshed time.Time
	debug := os.Getenv("PIXELBEAM_DEBUG") != ""
	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-failed:
			return fail(err)
		case now := <-tick.C:
			start := time.Now()
			held := reader.Held()
			if !app.Update(held, now) {
				return nil
			}
			updated := time.Now()
			if app.NeedsDraw(now) {
				app.Draw(canvas, now)
				display.Show(canvas.RGBA)
			}
			drawn := time.Now()
			if now.Sub(refreshed) >= refresh {
				refreshed = now
				display.Refresh()
			}
			if debug && (held != input.Held{} || time.Since(start) > 50*time.Millisecond) {
				fmt.Fprintf(os.Stderr, "%s late=%v held=%v update=%v draw=%v refresh=%v\n", start.Format("15:04:05.000"),
					start.Sub(now).Round(time.Millisecond), held, updated.Sub(start).Round(time.Millisecond),
					drawn.Sub(updated).Round(time.Millisecond), time.Since(drawn).Round(time.Millisecond))
			}
		}
	}
}
