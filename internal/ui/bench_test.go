package ui

import (
	"context"
	"testing"
	"time"

	"pixelbeam/internal/ui/gfx"
	"pixelbeam/internal/ui/input"
)

func BenchmarkSearchingFrame(b *testing.B) {
	c := instance(&testing.T{}, "bench", b.TempDir(), nil)
	app := New(context.Background(), c)
	img := gfx.New()
	now := time.Now()
	for b.Loop() {
		now = now.Add(time.Second / 15)
		app.Update(input.Held{}, now)
		app.Draw(img, now)
	}
}

func BenchmarkBackendCalls(b *testing.B) {
	c := instance(&testing.T{}, "bench", b.TempDir(), nil)
	for b.Loop() {
		c.PeerList()
		c.Items()
		c.Uploads()
		c.Config()
		c.IPs()
	}
}
