package ui

import (
	"context"
	"testing"
	"time"

	"pixelbeam/internal/library"
	"pixelbeam/internal/transfer"
	"pixelbeam/internal/ui/gfx"
	"pixelbeam/internal/ui/input"
)

func TestStopFromQueue(t *testing.T) {
	a := instance(t, "A", t.TempDir(), nil)
	app := New(context.Background(), a)
	src := transfer.Source{URL: "http://127.0.0.1:1"}
	for _, id := range []string{"snes/a.sfc", "snes/b.sfc", "snes/c.sfc"} {
		a.Enqueue(src, library.Game{ID: id, System: "snes", Title: id, Files: []library.File{{Path: id, Size: 1}}})
	}
	d := &driver{t: t, app: app, img: gfx.New(), now: time.Now()}
	d.press(input.X, input.A)
	d.save("stop")
	d.press(input.A)
	if got := a.Items(); got[0].State != transfer.Canceled || got[1].State != transfer.Waiting {
		t.Fatal(got)
	}
	d.press(input.Down, input.A, input.Down, input.A)
	for _, it := range a.Items() {
		if it.State != transfer.Canceled {
			t.Fatal(it)
		}
	}
	d.press(input.A)
	if a.Items()[1].State != transfer.Waiting {
		t.Fatal("a stopped one cannot be retried")
	}
}

func TestCancelTask(t *testing.T) {
	app := New(context.Background(), instance(t, "A", t.TempDir(), nil))
	d := &driver{t: t, app: app, img: gfx.New(), now: time.Now()}
	started, stopped, gaveUp := make(chan struct{}), make(chan struct{}), false
	app.task("x", func(ctx context.Context) func() {
		close(started)
		<-ctx.Done()
		close(stopped)
		return func() { t.Error("the result of a cancelled task was applied") }
	}, func() { gaveUp = true })
	<-started
	d.press(input.X)
	if _, ok := app.top().(*busyScreen); !ok {
		t.Fatal("X left the waiting screen")
	}
	d.save("busy")
	d.press(input.B)
	<-stopped
	time.Sleep(50 * time.Millisecond)
	d.frame(input.Held{})
	if _, ok := app.top().(*peersScreen); !ok || !gaveUp {
		t.Fatalf("%T %v", app.top(), gaveUp)
	}
}

// Giving up an offer also takes the question off the receiver's screen.
func TestCancelOffer(t *testing.T) {
	mine := t.TempDir()
	put(t, mine, "snes/a.sfc", "rom")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	receiver := New(ctx, nil)
	a := instance(t, "A", mine, nil)
	b := instance(t, "B", t.TempDir(), nil, receiver)
	receiver.SetBackend(b)
	a.Start(ctx)
	b.Start(ctx)
	peer, err := a.AddPeer(ctx, b.Addr())
	if err != nil {
		t.Fatal(err)
	}
	send, giveUp := context.WithCancel(ctx)
	go a.Send(send, peer, "", []string{"snes/a.sfc"})
	r := &driver{t: t, app: receiver, img: gfx.New(), now: time.Now()}
	r.until("question", func() bool { _, ok := receiver.top().(*offerScreen); return ok })
	giveUp()
	r.until("question gone", func() bool { _, ok := receiver.top().(*peersScreen); return ok })
}
