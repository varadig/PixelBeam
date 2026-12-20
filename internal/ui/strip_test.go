package ui

import (
	"context"
	"testing"
	"time"

	"pixelbeam/internal/core"
	"pixelbeam/internal/library"
	"pixelbeam/internal/server"
	"pixelbeam/internal/transfer"
	"pixelbeam/internal/ui/gfx"
	"pixelbeam/internal/ui/input"
)

type moving struct{ *core.Core }

func (moving) Items() []transfer.Item {
	return []transfer.Item{
		{ID: 1, Game: library.Game{Title: "Final Fantasy VII (Disc 1) – a long title"}, State: transfer.Running, Done: 210 << 20, Total: 500 << 20, Speed: 2.4 * (1 << 20), ETA: 2 * time.Minute},
		{ID: 2, Game: library.Game{Title: "Zeta"}, State: transfer.Waiting, Total: 1 << 20},
	}
}

func (moving) Uploads() []server.Upload {
	return []server.Upload{{Title: "Sent one", Sent: 3 << 20, Total: 4 << 20, State: server.UploadRunning}}
}

func TestCurrentJobPrefersRunning(t *testing.T) {
	j, rest, ok := current([]job{{title: "a", state: transfer.Done}, {title: "b", state: transfer.Waiting}, {title: "c", state: transfer.Running}})
	if !ok || j.title != "c" || rest != 1 {
		t.Fatal(j, rest, ok)
	}
	if _, _, ok := current([]job{{state: transfer.Failed}}); ok {
		t.Fatal("finished job shown")
	}
}

func TestProgressIsVisible(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	app := New(ctx, moving{instance(t, "A", t.TempDir(), nil)})
	d := &driver{t: t, app: app, img: gfx.New(), now: time.Now(), shot: 60}
	d.frame(input.Held{})
	d.save("strip")
	if got := d.img.RGBAAt(2, gfx.Height-footerH-stripH+1); got != gfx.Accent {
		t.Fatal("no progress bar", got)
	}
	d.press(input.X)
	d.save("transfers")
}
