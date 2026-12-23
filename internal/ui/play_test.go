package ui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pixelbeam/internal/config"
	"pixelbeam/internal/core"
	"pixelbeam/internal/detect"
	"pixelbeam/internal/netplay"
	"pixelbeam/internal/platform"
	"pixelbeam/internal/profiles"
	"pixelbeam/internal/server"
	"pixelbeam/internal/transfer"
	"pixelbeam/internal/ui/gfx"
	"pixelbeam/internal/ui/input"
)

func player(t *testing.T, name, roms string, app *App, cores ...string) *core.Core {
	t.Helper()
	dir := t.TempDir()
	for _, n := range cores {
		if err := os.WriteFile(filepath.Join(dir, n+"_libretro.so"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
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
	p.Config.HTTPPort, p.Config.DiscoveryPort = 0, 0
	c, err := core.New(p, core.Options{Play: &netplay.Runtime{Cores: filepath.Join(dir, "*_libretro.so")}, OnInvite: app.Invited})
	if err != nil {
		t.Fatal(err)
	}
	app.SetBackend(c)
	return c
}

func (d *driver) idle() {
	for range 12 {
		d.frame(input.Held{})
	}
}

func TestPlayTogether(t *testing.T) {
	mine, theirs := t.TempDir(), t.TempDir()
	put(t, mine, "nes/Shared.nes", "same")
	put(t, theirs, "nes/Shared.nes", "same")
	put(t, mine, "nes/Mine.nes", "only here")
	put(t, mine, "gba/Alone.gba", "one player")
	put(t, theirs, "gba/Alone.gba", "one player")
	put(t, mine, "nes/Version.nes", "aaaa")
	put(t, theirs, "nes/Version.nes", "bbbb")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	host, guest := New(ctx, nil), New(ctx, nil)
	a := player(t, "Host", mine, host, "fceumm", "nestopia")
	b := player(t, "Guest", theirs, guest, "fceumm", "nestopia", "snes9x")
	a.Start(ctx)
	b.Start(ctx)
	peer, err := a.AddPeer(ctx, b.Addr())
	if err != nil {
		t.Fatal(err)
	}
	h := &driver{t: t, app: host, img: gfx.New(), now: time.Now()}
	g := &driver{t: t, app: guest, img: gfx.New(), now: time.Now(), shot: 40}

	h.press(input.A, input.Up)
	h.save("direction")
	h.press(input.A)
	systems := host.top().(*systemsScreen)
	h.until("library", func() bool { return !systems.loading })
	if len(systems.systems) != 1 || len(systems.systems[0].games) != 2 {
		t.Fatal("wrong games", systems.systems)
	}
	h.press(input.A)
	h.save("games")
	h.press(input.A)
	h.save("core")
	h.press(input.A)
	h.save("inviting")
	g.until("question", func() bool { _, ok := guest.top().(*offerScreen); return ok })
	g.save("invited")
	g.idle()
	g.press(input.Down, input.A)
	h.until("declined", func() bool { return host.toast == host.tr("declined") })
	if host.Launch() != nil || guest.Launch() != nil {
		t.Fatal("started after being declined")
	}

	h.press(input.A)
	g.until("question", func() bool { _, ok := guest.top().(*offerScreen); return ok })
	g.idle()
	g.press(input.A)
	if _, ok := guest.top().(*busyScreen); !ok {
		t.Fatal("not waiting for the host")
	}
	g.save("waiting")
	for end := time.Now().Add(10 * time.Second); host.Update(input.Held{}, time.Now()); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the host did not start")
		}
	}
	s := host.Launch()
	if s == nil || s.Host != "" || s.Core != "fceumm" || s.ROM != filepath.Join(mine, "nes", "Shared.nes") {
		t.Fatal(s)
	}

	src := transfer.Source{URL: peer.URL()}
	for _, x := range a.Local() {
		if x.Title == "Shared" {
			continue // asks the user
		}
		_, err := a.Invite(ctx, src, x, "fceumm")
		switch x.Title {
		case "Version":
			if err != server.ErrOtherGame {
				t.Fatal(err)
			}
		case "Mine":
			if err != server.ErrNoGame {
				t.Fatal(err)
			}
		case "Alone":
			if err == nil {
				t.Fatal("no core for it")
			}
		}
	}
}

func TestInviteWithoutInterface(t *testing.T) {
	roms := t.TempDir()
	put(t, roms, "nes/a.nes", "rom")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a := player(t, "A", roms, New(ctx, nil), "fceumm")
	a.Start(ctx)
	b := instance(t, "B", roms, nil)
	b.Start(ctx)
	peer, err := a.AddPeer(ctx, b.Addr())
	if err != nil {
		t.Fatal(err)
	}
	src := transfer.Source{URL: peer.URL()}
	if _, err := a.PlayCores(ctx, src); err != core.ErrOldPeer {
		t.Fatal(err)
	}
	if _, err := a.Invite(ctx, src, a.Local()[0], "fceumm"); err == nil {
		t.Fatal("invited to nothing")
	}
}

// The background service takes the invitation and leaves it for the interface,
// which opens as another program.
func TestInviteHandoff(t *testing.T) {
	mine, theirs := t.TempDir(), t.TempDir()
	put(t, mine, "nes/Shared.nes", "same")
	put(t, theirs, "nes/Shared.nes", "same")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	host := New(ctx, nil)
	a := player(t, "Host", mine, host, "fceumm")
	b := player(t, "Guest", theirs, New(ctx, nil), "fceumm")
	b.SetOnInvite(func(inv core.Invitation) error { return b.SaveInvite(inv) })
	a.Start(ctx)
	b.Start(ctx)
	peer, err := a.AddPeer(ctx, b.Addr())
	if err != nil {
		t.Fatal(err)
	}
	h := &driver{t: t, app: host, img: gfx.New(), now: time.Now()}
	started := make(chan error, 1)
	go func() {
		_, err := a.Invite(ctx, transfer.Source{URL: peer.URL()}, a.Local()[0], "fceumm")
		started <- err
	}()

	// The interface starts after the service has left the invitation.
	file := filepath.Join(b.Platform.DataDir, "invite.json")
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(file); err == nil {
			break
		} else if time.Now().After(end) {
			t.Fatal("no invitation left")
		}
	}
	ui := New(ctx, b)
	g := &driver{t: t, app: ui, img: gfx.New(), now: time.Now(), shot: 40}
	g.until("question", func() bool { _, ok := ui.top().(*offerScreen); return ok })
	g.save("handoff")
	if _, ok := b.PendingInvite(); ok {
		t.Fatal("the invitation was not taken from the file")
	}
	g.idle()
	g.press(input.A)
	if err := <-started; err != nil {
		t.Fatal(err)
	}
	h.idle()

	// An invitation nobody answers in time is not shown.
	b.SaveInvite(core.Invitation{From: "x", Port: 1, Token: "t", Expires: time.Now().Add(-time.Second)})
	if _, ok := b.PendingInvite(); ok {
		t.Fatal("expired invitation")
	}
}

func TestNotice(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	app := New(ctx, nil)
	player(t, "A", t.TempDir(), app, "fceumm")
	app.Notice("playNoLink", "Different cores.")
	e, ok := app.top().(*errorScreen)
	if !ok || e.message != app.tr("playNoLink")+": Different cores." {
		t.Fatal(app.top())
	}
}

func TestMakeFolders(t *testing.T) {
	roms := t.TempDir()
	put(t, roms, "snes/Game.sfc", "rom")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	app := New(ctx, nil)
	app.SetBackend(instance(t, "A", roms, nil))
	app.OpenFolder = func(string) error { return nil }
	d := &driver{t: t, app: app, img: gfx.New(), now: time.Now()}
	d.frame(input.Held{})
	d.press(input.Start, input.Down, input.A)
	if want := fmt.Sprintf("%s: ", app.tr("foldersMade")); !strings.HasPrefix(app.toast, want) {
		t.Fatal("toast:", app.toast)
	}
	for _, name := range []string{"nes", "psx"} {
		if _, err := os.Stat(filepath.Join(roms, name)); err != nil {
			t.Fatal("missing", name)
		}
	}
	d.press(input.A)
	if app.toast != app.tr("foldersAll") {
		t.Fatal("toast:", app.toast)
	}
}
