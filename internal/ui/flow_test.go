package ui

import (
	"context"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"pixelbeam/internal/config"
	"pixelbeam/internal/core"
	"pixelbeam/internal/detect"
	"pixelbeam/internal/platform"
	"pixelbeam/internal/profiles"
	"pixelbeam/internal/transfer"
	"pixelbeam/internal/ui/gfx"
	"pixelbeam/internal/ui/input"
)

func instance(t *testing.T, name, roms string, decide func(context.Context, transfer.Conflict) transfer.Decision, accept ...*App) *core.Core {
	t.Helper()
	cfg := config.Default()
	cfg.DeviceName = name
	p, err := platform.Resolve(platform.Options{
		Set: profiles.Builtin(), Facts: &detect.Facts{GOARCH: "amd64"}, Config: cfg,
		OS: "sim", Device: "sim", Roms: []string{roms},
	})
	if err != nil {
		t.Fatal(err)
	}
	p.DataDir = t.TempDir()
	// Free ports; discovery between test instances would find real devices too.
	p.Config.HTTPPort, p.Config.DiscoveryPort = 0, 0
	o := core.Options{Decide: decide}
	for _, app := range accept {
		o.Accept, o.AcceptSaves = app.Accept, app.AcceptSaves
	}
	c, err := core.New(p, o)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

type driver struct {
	t    *testing.T
	app  *App
	img  *gfx.Image
	now  time.Time
	shot int
}

func (d *driver) frame(held input.Held) {
	d.now = d.now.Add(50 * time.Millisecond)
	if !d.app.Update(held, d.now) {
		d.t.Fatal("app quit")
	}
	d.app.Draw(d.img, d.now)
}

func (d *driver) press(buttons ...input.Button) {
	for _, b := range buttons {
		var held input.Held
		held[b] = true
		d.frame(held)
		d.frame(input.Held{})
	}
}

func (d *driver) until(what string, ok func() bool) {
	d.t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		d.frame(input.Held{})
		if ok() {
			return
		}
	}
	d.t.Fatal("timeout: " + what)
}

// save writes the frame if PIXELBEAM_SCREENSHOTS names a directory.
func (d *driver) save(name string) {
	dir := os.Getenv("PIXELBEAM_SCREENSHOTS")
	if dir == "" {
		return
	}
	d.shot++
	f, err := os.Create(filepath.Join(dir, string(rune('0'+d.shot/10))+string(rune('0'+d.shot%10))+"-"+name+".png"))
	if err != nil {
		d.t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, d.img.RGBA); err != nil {
		d.t.Fatal(err)
	}
}

func put(t *testing.T, root, name, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(name))
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestWholeFlow(t *testing.T) {
	theirs, mine := t.TempDir(), t.TempDir()
	put(t, theirs, "snes/Árvíztűrő tükörfúrógép – egy nagyon hosszú című játék a görgetéshez.sfc", "0123456789")
	put(t, theirs, "snes/Zeta.sfc", "new version")
	put(t, theirs, "psx/Disc.cue", "FILE \"Disc.bin\" BINARY\n")
	put(t, theirs, "psx/Disc.bin", "data")
	put(t, mine, "snes/Zeta.sfc", "old")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	app := New(ctx, nil)
	b := instance(t, "Anbernic", theirs, nil)
	b.Start(ctx)
	a := instance(t, "GamePi20", mine, app.Decide)
	app.SetBackend(a)
	a.Start(ctx)
	d := &driver{t: t, app: app, img: gfx.New(), now: time.Now()}

	d.frame(input.Held{})
	d.save("search")
	// The listener has no fixed port in the test, so the peer is added directly.
	if _, err := a.AddPeer(ctx, b.Addr()); err != nil {
		t.Fatal(err)
	}
	d.frame(input.Held{})
	d.save("peers")

	d.press(input.A)
	d.save("direction")
	d.press(input.A)
	systems := app.top().(*systemsScreen)
	d.until("library", func() bool { return !systems.loading })
	d.save("systems")
	if len(systems.systems) != 2 || systems.systems[0].id != "psx" {
		t.Fatalf("%+v", systems.systems)
	}

	d.press(input.Down, input.A)
	games := app.top().(*gamesScreen)
	d.save("games")
	d.press(input.A)
	d.until("download", func() bool { return len(a.Items()) == 1 && a.Items()[0].State == transfer.Done })
	d.until("rescan", func() bool { return len(a.Local()) == 2 })
	d.save("owned")
	d.press(input.Y)
	for range slices.Index(viewItems, "missingFilter") {
		d.press(input.Down)
	}
	d.press(input.A)
	d.save("view")
	d.press(input.B)
	if got := games.visible(app.owned(), app.order); len(got) != 1 || got[0].Title != "Zeta" {
		t.Fatalf("missing only: %+v", got)
	}

	// Zeta exists with another size: the confirm screen asks.
	d.press(input.A)
	d.until("conflict", func() bool { _, ok := app.top().(*confirmScreen); return ok })
	d.save("conflict")
	d.press(input.Down, input.Down, input.A)
	d.until("overwrite", func() bool { return a.Items()[1].State == transfer.Done })
	if got, _ := os.ReadFile(filepath.Join(mine, "snes", "Zeta.sfc")); string(got) != "new version" {
		t.Fatalf("%q", got)
	}

	d.press(input.X)
	d.save("queue")
	d.press(input.B, input.Start)
	d.save("menu")
	d.press(input.Down, input.A)
	if a.PIN() == "" {
		t.Fatal("PIN mode not on")
	}
	d.press(input.Down, input.Down, input.Down, input.Down, input.Down, input.Down, input.A)
	d.save("info")
	d.press(input.B, input.Up, input.A)
	d.save("editor")
	d.press(input.B, input.Start)
	for app.top().(*menuScreen).list.sel != slices.Index(menuItems, "addIP") {
		d.press(input.Down)
	}
	d.press(input.A)
	d.save("ip")

	var quit input.Held
	quit[input.Start], quit[input.Select] = true, true
	if app.Update(quit, d.now) {
		t.Fatal("Select+Start does not quit")
	}
}

func TestPinProtectedPeer(t *testing.T) {
	theirs := t.TempDir()
	put(t, theirs, "gba/a.gba", "rom")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	b := instance(t, "B", theirs, nil)
	if err := b.SetConfig(func(c *config.Config) { c.RequirePin = true }); err != nil {
		t.Fatal(err)
	}
	b.Start(ctx)
	a := instance(t, "A", t.TempDir(), nil)
	a.Start(ctx)
	if _, err := a.AddPeer(ctx, b.Addr()); err != nil {
		t.Fatal(err)
	}
	app := New(ctx, a)
	d := &driver{t: t, app: app, img: gfx.New(), now: time.Now()}
	d.press(input.A, input.A)
	d.until("pin prompt", func() bool { _, ok := app.top().(*editor); return ok })
	d.save("pin")
	app.top().(*editor).value = []rune(b.PIN())
	d.press(input.A)
	systems := app.top().(*systemsScreen)
	d.until("library", func() bool { return len(systems.systems) == 1 })
}
