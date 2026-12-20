//go:build sim

// Package sim shows the interface in a window on a PC.
package sim

import (
	"context"
	"image/png"
	"os"
	"path/filepath"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"pixelbeam/internal/ui"
	"pixelbeam/internal/ui/gfx"
	"pixelbeam/internal/ui/input"
)

const (
	scale           = 3
	screenshotDelay = 3 * time.Second
)

var keys = map[input.Button][]ebiten.Key{
	input.Up: {ebiten.KeyArrowUp}, input.Down: {ebiten.KeyArrowDown},
	input.Left: {ebiten.KeyArrowLeft}, input.Right: {ebiten.KeyArrowRight},
	input.A: {ebiten.KeyZ}, input.B: {ebiten.KeyX}, input.X: {ebiten.KeyA}, input.Y: {ebiten.KeyS},
	input.L: {ebiten.KeyQ}, input.R: {ebiten.KeyW},
	input.Start: {ebiten.KeyEnter}, input.Select: {ebiten.KeyShiftLeft, ebiten.KeyShiftRight},
}

type game struct {
	ctx        context.Context
	app        *ui.App
	canvas     *gfx.Image
	failed     <-chan error
	screenshot string
	started    time.Time
}

func (g *game) Update() error {
	select {
	case err := <-g.failed:
		return err
	case <-g.ctx.Done():
		return ebiten.Termination
	default:
	}
	var held input.Held
	for b, list := range keys {
		for _, k := range list {
			held[b] = held[b] || ebiten.IsKeyPressed(k)
		}
	}
	now := time.Now()
	if !g.app.Update(held, now) {
		return ebiten.Termination
	}
	if g.app.NeedsDraw(now) {
		g.app.Draw(g.canvas, now)
	}
	if g.screenshot != "" && now.Sub(g.started) >= screenshotDelay {
		if err := g.save(); err != nil {
			return err
		}
		return ebiten.Termination
	}
	return nil
}

func (g *game) save() error {
	if err := os.MkdirAll(filepath.Dir(g.screenshot), 0o755); err != nil {
		return err
	}
	f, err := os.Create(g.screenshot)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := png.Encode(f, g.canvas.RGBA); err != nil {
		return err
	}
	return f.Close()
}

func (g *game) Draw(screen *ebiten.Image) { screen.WritePixels(g.canvas.Pix) }

func (g *game) Layout(int, int) (int, int) { return gfx.Width, gfx.Height }

func Run(ctx context.Context, app *ui.App, failed <-chan error, screenshot string) error {
	ebiten.SetWindowSize(gfx.Width*scale, gfx.Height*scale)
	ebiten.SetWindowTitle("PixelBeam – simulator")
	ebiten.SetRunnableOnUnfocused(true)
	return ebiten.RunGame(&game{ctx: ctx, app: app, canvas: gfx.New(), failed: failed, screenshot: screenshot, started: time.Now()})
}
