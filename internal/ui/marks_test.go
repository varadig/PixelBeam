package ui

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"pixelbeam/internal/transfer"
	"pixelbeam/internal/ui/gfx"
	"pixelbeam/internal/ui/input"
)

func (d *driver) hold(b input.Button) {
	var held input.Held
	held[b] = true
	for range int(holdTime/(50*time.Millisecond)) + 2 {
		d.frame(held)
	}
	d.frame(input.Held{})
}

func TestMarking(t *testing.T) {
	theirs, mine := t.TempDir(), t.TempDir()
	for _, name := range []string{"snes/RPG/a.sfc", "snes/RPG/deep/b.sfc", "snes/c.sfc", "snes/d.sfc", "gba/e.gba", "gba/x/f.gba"} {
		put(t, theirs, name, name)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	app := New(ctx, nil)
	b := instance(t, "B", theirs, nil)
	b.Start(ctx)
	a := instance(t, "A", mine, app.Decide)
	app.SetBackend(a)
	a.Start(ctx)
	if _, err := a.AddPeer(ctx, b.Addr()); err != nil {
		t.Fatal(err)
	}
	d := &driver{t: t, app: app, img: gfx.New(), now: time.Now()}
	d.press(input.A, input.A)
	systems := app.top().(*systemsScreen)
	d.until("library", func() bool { return !systems.loading })

	d.hold(input.A)
	if len(systems.marked) != 1 || app.top() != screen(systems) {
		t.Fatal("holding does not mark", systems.marked)
	}
	d.save("marking-systems")
	d.press(input.B)
	if systems.marked != nil || app.top() != screen(systems) {
		t.Fatal("B does not cancel")
	}

	d.press(input.Down, input.A)
	games := app.top().(*gamesScreen)
	if len(games.entries) != 4 || !games.entries[0].up || games.entries[1].folder != "RPG" {
		t.Fatalf("%+v", games.entries)
	}
	d.hold(input.A)
	if len(games.marked) != 2 {
		t.Fatal("the folder is not marked with its subfolder", games.marked)
	}
	d.press(input.Right, input.Down, input.A)
	child := app.top().(*gamesScreen)
	if child.dir != "RPG" || len(child.marked) != 1 {
		t.Fatal(child.dir, child.marked)
	}
	d.save("marking-subfolder")
	d.press(input.Up, input.Up, input.A)
	if app.top() != screen(games) {
		t.Fatal("..", app.top())
	}
	d.save("marking-games")
	d.press(input.Down, input.A, input.Y)
	if games.marked != nil {
		t.Fatal("still marking")
	}
	d.until("downloads", func() bool {
		items := a.Items()
		return len(items) == 2 && items[0].State == transfer.Done && items[1].State == transfer.Done
	})

	d.until("rescan", func() bool { return len(a.Local()) == 2 })

	// The whole system folder, without what is already here.
	d.press(input.B)
	d.hold(input.A)
	d.press(input.Select, input.Y)
	d.until("all", func() bool { return len(a.Local()) == 6 })
	if len(a.Items()) != 6 {
		t.Fatal(a.Items())
	}
	if _, err := os.Stat(filepath.Join(mine, "snes", "RPG", "deep", "b.sfc")); err != nil {
		t.Fatal(err)
	}
}

func TestMouseHold(t *testing.T) {
	a := New(context.Background(), instance(t, "A", t.TempDir(), nil))
	s := &systemsScreen{systems: []systemCount{{id: "snes", name: "SNES"}}}
	a.push(s)
	d := &driver{t: t, app: a, img: gfx.New(), now: time.Now()}
	d.frame(input.Held{})
	a.MouseDown(20, bodyTop+2)
	for range 12 {
		d.frame(input.Held{})
	}
	a.MouseUp()
	if len(s.marked) != 1 || a.top() != screen(s) {
		t.Fatal(s.marked)
	}
	a.Click(20, bodyTop+2)
	if len(s.marked) != 0 {
		t.Fatal("a click does not unmark", s.marked)
	}
}
