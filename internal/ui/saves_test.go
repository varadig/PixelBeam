package ui

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"pixelbeam/internal/config"
	"pixelbeam/internal/core"
	"pixelbeam/internal/saves"
	"pixelbeam/internal/server"
	"pixelbeam/internal/transfer"
	"pixelbeam/internal/ui/gfx"
	"pixelbeam/internal/ui/input"
)

func read(t *testing.T, p ...string) string {
	t.Helper()
	data, _ := os.ReadFile(filepath.Join(p...))
	return string(data)
}

// A backs everything up to the server, B takes it from there, then B sends a
// save straight to A.
func TestSaves(t *testing.T) {
	mine, theirs, store := t.TempDir(), t.TempDir(), t.TempDir()
	for _, dir := range []string{mine, theirs} {
		put(t, dir, "snes/Zelda.sfc", "rom")
		put(t, dir, "snes/Mario.sfc", "rom2")
	}
	put(t, mine, "snes/Zelda.srm", "battery")
	put(t, mine, "snes/Zelda.state1", "snapshot")
	put(t, mine, "snes/Mario.state.auto", "auto")
	put(t, theirs, "snes/Zelda.srm", "old one")
	// A has no such game, so its save is not offered for sending.
	put(t, theirs, "snes/Only here.sfc", "rom3")
	put(t, theirs, "snes/Only here.srm", "local")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ua, ub := New(ctx, nil), New(ctx, nil)
	a := instance(t, "A", mine, nil, ua)
	b := instance(t, "B", theirs, nil, ub)
	srv := instance(t, "Server", t.TempDir(), nil)
	srv.SetSaveStore(store)
	ua.SetBackend(a)
	ub.SetBackend(b)
	for _, c := range []*core.Core{a, b, srv} {
		c.Start(ctx)
	}
	serverPeer, err := a.AddPeer(ctx, srv.Addr())
	if err != nil {
		t.Fatal(err)
	}

	res, err := a.SendSaves(ctx, serverPeer, "", a.LocalSaves())
	if err != nil || res.Written != 2 || len(res.Failed) != 0 {
		t.Fatal(res, err)
	}
	if res, err = a.SendSaves(ctx, serverPeer, "", a.LocalSaves()); err != nil || res.Same != 2 {
		t.Fatal("sent twice", res, err)
	}

	src := transfer.Source{URL: serverPeer.URL()}
	sets, err := b.RemoteSaves(ctx, src)
	if err != nil || len(sets) != 2 || saves.Label(sets[0].Device) != "A" {
		t.Fatal(sets, err)
	}
	if res, err = b.FetchSaves(ctx, src, sets); err != nil || res.Written != 2 {
		t.Fatal(res, err)
	}
	for name, want := range map[string]string{"Zelda.srm": "battery", "Zelda.state1": "snapshot", "Mario.state.auto": "auto"} {
		if got := read(t, theirs, "snes", name); got != want {
			t.Fatal(name, got)
		}
	}
	kept, _ := filepath.Glob(filepath.Join(b.Platform.DataDir, "save-history", "snes", "Zelda", "*", "_", "Zelda.srm"))
	if len(kept) != 1 || read(t, kept[0]) != "old one" {
		t.Fatal("the replaced save is not kept", kept)
	}

	// The user interface, device to device.
	put(t, theirs, "snes/Mario.state.auto", "newer")
	if _, err := b.AddPeer(ctx, a.Addr()); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	s := &driver{t: t, app: ub, img: gfx.New(), now: now}
	r := &driver{t: t, app: ua, img: gfx.New(), now: now, shot: 40}
	s.press(input.A, input.Down, input.Down, input.Down, input.A)
	list := ub.top().(*savesScreen)
	s.until("saves", func() bool { return len(list.sets) == 2 })
	s.press(input.A, input.A) // Mario, confirmed
	r.until("question", func() bool { _, ok := ua.top().(*offerScreen); return ok })
	for range 12 {
		r.frame(input.Held{})
	}
	r.press(input.A)
	s.until("sent", func() bool { _, ok := ub.top().(*savesScreen); return ok })
	r.until("told", func() bool { return ua.offered == 1 && ua.toast != "" })
	for _, c := range []*core.Core{a, b} {
		if st := c.SaveStatus(); st.Active || st.Total == 0 || st.Done != st.Total {
			t.Fatal("progress", st)
		}
	}
	if got := read(t, mine, "snes", "Mario.state.auto"); got != "newer" {
		t.Fatal(got)
	}

	list.hold(ub)
	s.press(input.Select)
	if len(list.marked) != 2 {
		t.Fatal(list.marked)
	}
	s.press(input.B)
	if list.marked != nil {
		t.Fatal("still marking")
	}
}

// A downloaded or offered game brings its saves, but replaces none.
func TestSavesWithGames(t *testing.T) {
	mine, theirs := t.TempDir(), t.TempDir()
	put(t, mine, "snes/New.sfc", "rom")
	put(t, mine, "snes/New.srm", "battery")
	put(t, mine, "snes/New.state", "snapshot")
	put(t, mine, "snes/Kept.sfc", "rom2")
	put(t, mine, "snes/Kept.srm", "theirs")
	put(t, theirs, "snes/Kept.srm", "mine")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a := instance(t, "A", mine, nil)
	b := instance(t, "B", theirs, nil)
	on := func(c *config.Config) { c.SavesWithGames = true }
	if err := b.SetConfig(on); err != nil {
		t.Fatal(err)
	}
	a.Start(ctx)
	b.Start(ctx)
	peer, err := b.AddPeer(ctx, a.Addr())
	if err != nil {
		t.Fatal(err)
	}
	src := transfer.Source{URL: peer.URL()}
	games, err := b.RemoteGames(ctx, src)
	if err != nil || len(games) != 2 {
		t.Fatal(games, err)
	}
	for _, g := range games {
		b.Enqueue(src, g)
	}
	notes := func() (out []string) {
		for _, it := range b.Items() {
			out = append(out, it.SaveNote)
		}
		return out
	}
	want := []string{transfer.SavesKept, transfer.SavesCopied}
	for end := time.Now().Add(10 * time.Second); !slices.Equal(notes(), want); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal(notes())
		}
	}
	if read(t, theirs, "snes", "New.srm") != "battery" || read(t, theirs, "snes", "New.state") != "snapshot" || read(t, theirs, "snes", "Kept.srm") != "mine" {
		t.Fatal("wrong saves")
	}
}

func TestSavesRefused(t *testing.T) {
	mine := t.TempDir()
	put(t, mine, "snes/a.sfc", "rom")
	put(t, mine, "snes/a.srm", "save")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a := instance(t, "A", mine, nil)
	b := instance(t, "B", t.TempDir(), nil)
	a.Start(ctx)
	b.Start(ctx)
	peer, err := a.AddPeer(ctx, b.Addr())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.SendSaves(ctx, peer, "", a.LocalSaves()); err != server.ErrDeclined {
		t.Fatal(err)
	}
}
