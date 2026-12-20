package ui

import (
	"context"
	"testing"
	"time"

	"pixelbeam/internal/ui/gfx"
	"pixelbeam/internal/ui/input"
)

func TestSplash(t *testing.T) {
	a := New(context.Background(), nil)
	start := time.Now()
	a.now = start
	a.Splash(start.Add(SplashTime))
	a.Press(input.Start)
	a.Click(10, gfx.Height-1)
	if len(a.stack) != 1 {
		t.Error("input accepted during the splash")
	}
	c := gfx.New()
	a.Draw(c, start)
	if c.RGBAAt(160, 60) != SplashImage().RGBAAt(160, 60) || !a.NeedsDraw(start.Add(SplashTime)) {
		t.Error("splash not drawn, or no redraw after it")
	}
}
