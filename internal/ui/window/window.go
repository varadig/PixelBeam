//go:build sim || windows || (linux && (amd64 || 386))

// Package window shows the interface in a window on a PC.
package window

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"pixelbeam/internal/ui"
	"pixelbeam/internal/ui/gfx"
	"pixelbeam/internal/ui/input"
	"pixelbeam/packaging/art"
)

const (
	scale           = 3
	screenshotDelay = 3 * time.Second
)

var keys = map[input.Button][]ebiten.Key{
	input.Up: {ebiten.KeyArrowUp}, input.Down: {ebiten.KeyArrowDown},
	input.Left: {ebiten.KeyArrowLeft}, input.Right: {ebiten.KeyArrowRight},
	input.A: {ebiten.KeyZ, ebiten.KeyEnter}, input.B: {ebiten.KeyX, ebiten.KeyEscape, ebiten.KeyBackspace},
	input.X: {ebiten.KeyA}, input.Y: {ebiten.KeyS},
	input.L: {ebiten.KeyQ, ebiten.KeyPageUp}, input.R: {ebiten.KeyW, ebiten.KeyPageDown},
	input.Start: {ebiten.KeyTab, ebiten.KeyF1}, input.Select: {ebiten.KeyShiftLeft, ebiten.KeyShiftRight},
}

// By position, as on an Xbox pad: the bottom button selects.
var buttons = map[input.Button]ebiten.StandardGamepadButton{
	input.Up: ebiten.StandardGamepadButtonLeftTop, input.Down: ebiten.StandardGamepadButtonLeftBottom,
	input.Left: ebiten.StandardGamepadButtonLeftLeft, input.Right: ebiten.StandardGamepadButtonLeftRight,
	input.A: ebiten.StandardGamepadButtonRightBottom, input.B: ebiten.StandardGamepadButtonRightRight,
	input.X: ebiten.StandardGamepadButtonRightLeft, input.Y: ebiten.StandardGamepadButtonRightTop,
	input.L: ebiten.StandardGamepadButtonFrontTopLeft, input.R: ebiten.StandardGamepadButtonFrontTopRight,
	input.Start: ebiten.StandardGamepadButtonCenterRight, input.Select: ebiten.StandardGamepadButtonCenterLeft,
}

const deadZone = 0.5

func gamepads(held *input.Held, ids []ebiten.GamepadID) {
	for _, id := range ids {
		for b, button := range buttons {
			held[b] = held[b] || ebiten.IsStandardGamepadButtonPressed(id, button)
		}
		x := ebiten.StandardGamepadAxisValue(id, ebiten.StandardGamepadAxisLeftStickHorizontal)
		y := ebiten.StandardGamepadAxisValue(id, ebiten.StandardGamepadAxisLeftStickVertical)
		held[input.Left] = held[input.Left] || x < -deadZone
		held[input.Right] = held[input.Right] || x > deadZone
		held[input.Up] = held[input.Up] || y < -deadZone
		held[input.Down] = held[input.Down] || y > deadZone
	}
}

type game struct {
	ctx        context.Context
	app        *ui.App
	canvas     *gfx.Image
	failed     <-chan error
	screenshot string
	started    time.Time
	f11        bool
	cursor     image.Point
	// Keys used for typing do not count as buttons until released.
	typed map[ebiten.Key]bool
}

var editKeys = map[ebiten.Key]ui.Key{
	ebiten.KeyArrowLeft: ui.KeyLeft, ebiten.KeyArrowRight: ui.KeyRight,
	ebiten.KeyHome: ui.KeyHome, ebiten.KeyEnd: ui.KeyEnd, ebiten.KeyTab: ui.KeyTab,
	ebiten.KeyBackspace: ui.KeyBackspace, ebiten.KeyDelete: ui.KeyDelete,
	ebiten.KeyEnter: ui.KeyEnter, ebiten.KeyNumpadEnter: ui.KeyEnter, ebiten.KeyEscape: ui.KeyEscape,
}

// repeats tells whether a key held for so many ticks types again.
func repeats(ticks int) bool {
	delay, every := ebiten.TPS()*3/10, max(1, ebiten.TPS()/15)
	return ticks == 1 || (ticks > delay && (ticks-delay)%every == 0)
}

func (g *game) keyboard() {
	for _, r := range ebiten.AppendInputChars(nil) {
		g.app.Type(r)
	}
	for _, k := range inpututil.AppendPressedKeys(nil) {
		if !repeats(inpututil.KeyPressDuration(k)) {
			continue
		}
		switch e, ok := editKeys[k]; {
		case ok:
			g.app.Key(e)
		case k == ebiten.KeyArrowUp:
			g.app.Press(input.Up)
		case k == ebiten.KeyArrowDown:
			g.app.Press(input.Down)
		}
		// Enter or Escape may have closed the editor.
		if !g.app.Typing() {
			return
		}
	}
}

func (g *game) Update() error {
	select {
	case err := <-g.failed:
		return err
	case <-g.ctx.Done():
		return ebiten.Termination
	default:
	}
	typing := g.app.Typing()
	for k := range g.typed {
		if !ebiten.IsKeyPressed(k) {
			delete(g.typed, k)
		}
	}
	if typing {
		for _, k := range inpututil.AppendPressedKeys(nil) {
			g.typed[k] = true
		}
	}
	var held input.Held
	for b, list := range keys {
		for _, k := range list {
			held[b] = held[b] || (ebiten.IsKeyPressed(k) && !g.typed[k])
		}
	}
	gamepads(&held, ebiten.AppendGamepadIDs(nil))
	if ebiten.IsKeyPressed(ebiten.KeyF11) {
		if !g.f11 {
			ebiten.SetFullscreen(!ebiten.IsFullscreen())
		}
		g.f11 = true
	} else {
		g.f11 = false
	}
	now := time.Now()
	if !g.app.Update(held, now) {
		return ebiten.Termination
	}
	if typing {
		g.keyboard()
	}
	g.mouse()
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

func (g *game) mouse() {
	at := image.Pt(ebiten.CursorPosition())
	// A resting pointer must not take the selection from the keys.
	if at != g.cursor {
		g.cursor = at
		g.app.Hover(at.X, at.Y)
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		g.app.MouseDown(at.X, at.Y)
	}
	if inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonLeft) {
		g.app.MouseUp()
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight) {
		g.app.Press(input.B)
	}
	switch _, dy := ebiten.Wheel(); {
	case dy > 0:
		g.app.Press(input.Up)
	case dy < 0:
		g.app.Press(input.Down)
	}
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

func Run(ctx context.Context, app *ui.App, failed <-chan error, screenshot string, fullscreen bool) error {
	app.OpenFolder = opener()
	app.Keyboard = true
	app.Splash(time.Now().Add(ui.SplashTime))
	icon, err := png.Decode(bytes.NewReader(art.Icon))
	if err != nil {
		return err
	}
	ebiten.SetWindowIcon([]image.Image{icon})
	ebiten.SetFullscreen(fullscreen)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	ebiten.SetWindowSize(gfx.Width*scale, gfx.Height*scale)
	ebiten.SetWindowTitle("PixelBeam")
	ebiten.SetRunnableOnUnfocused(true)
	g := &game{ctx: ctx, app: app, canvas: gfx.New(), failed: failed, screenshot: screenshot, started: time.Now(), typed: map[ebiten.Key]bool{}}
	// The class name ties the window to the desktop entry, and so to its icon.
	return ebiten.RunGameWithOptions(g, &ebiten.RunGameOptions{X11ClassName: "PixelBeam", X11InstanceName: "PixelBeam"})
}
