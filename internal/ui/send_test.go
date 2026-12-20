package ui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pixelbeam/internal/config"
	"pixelbeam/internal/core"
	"pixelbeam/internal/server"
	"pixelbeam/internal/transfer"
	"pixelbeam/internal/ui/gfx"
	"pixelbeam/internal/ui/input"
)

func TestSend(t *testing.T) {
	mine, theirs := t.TempDir(), t.TempDir()
	big := strings.Repeat("x", 1<<20)
	put(t, mine, "snes/Send me.sfc", big)
	put(t, mine, "snes/Shared.sfc", "same")
	put(t, theirs, "snes/Shared.sfc", "same")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sender, receiver := New(ctx, nil), New(ctx, nil)
	a := instance(t, "Sender", mine, nil, sender)
	b := instance(t, "Receiver", theirs, nil, receiver)
	sender.SetBackend(a)
	receiver.SetBackend(b)
	// Both ask for a PIN: the sender's travels with the offer, the receiver's is typed.
	for _, c := range []*core.Core{a, b} {
		if err := c.SetConfig(func(c *config.Config) { c.RequirePin = true }); err != nil {
			t.Fatal(err)
		}
		c.Start(ctx)
	}
	if _, err := a.AddPeer(ctx, b.Addr()); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	s := &driver{t: t, app: sender, img: gfx.New(), now: now}
	r := &driver{t: t, app: receiver, img: gfx.New(), now: now, shot: 40}

	s.press(input.A, input.Down, input.A)
	s.until("pin prompt", func() bool { _, ok := sender.top().(*editor); return ok })
	sender.top().(*editor).value = []rune(b.PIN())
	s.press(input.A)
	systems := sender.top().(*systemsScreen)
	s.until("library", func() bool { return len(systems.systems) == 1 })
	s.press(input.A)
	games := sender.top().(*gamesScreen)
	list := games.visible(games.there(sender), sortOrder{})
	if len(list) != 2 || list[0].Title != "Send me" || !games.there(sender)[core.Key(list[1])] {
		t.Fatal("the shared game is not marked", list)
	}
	s.press(input.A)
	s.save("offered")

	r.until("question", func() bool { _, ok := receiver.top().(*offerScreen); return ok })
	r.save("incoming")
	for range 12 {
		r.frame(input.Held{})
	}
	r.press(input.A)
	r.until("received", func() bool { return len(b.Items()) == 1 && b.Items()[0].State == transfer.Done })
	r.save("received")
	if got, _ := os.ReadFile(filepath.Join(theirs, "snes", "Send me.sfc")); string(got) != big {
		t.Fatal("wrong content", len(got))
	}
	s.until("sender sees it", func() bool {
		u := a.Uploads()
		return len(u) == 1 && u[0].State == server.UploadDone && u[0].Sent == u[0].Total
	})
	s.press(input.X)
	s.save("sent")
}

func TestSendDeclinedWithoutInterface(t *testing.T) {
	mine := t.TempDir()
	put(t, mine, "snes/a.sfc", "rom")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a := instance(t, "A", mine, nil)
	a.Start(ctx)
	b := instance(t, "B", t.TempDir(), nil)
	b.Start(ctx)
	peer, err := a.AddPeer(ctx, b.Addr())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Send(ctx, peer, "", []string{"snes/a.sfc"}); err != server.ErrDeclined {
		t.Fatal(err)
	}
	if len(b.Items()) != 0 {
		t.Fatal("queued anyway")
	}
}
