package ui

import (
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pixelbeam/internal/ui/gfx"
	"pixelbeam/internal/ui/input"
)

func TestButtonTestEndsInReport(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "gba/a.gba", "rom")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a := New(ctx, nil)
	c := instance(t, "A", dir, nil)
	a.SetBackend(c)
	if err := os.WriteFile(filepath.Join(c.Info().DataDir, "pixelbeam.log"),
		[]byte(strings.Repeat("peer 192.168.0.10 failed\n", 40)+"button 315 (start) on \"x\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var queue []string
	a.RawPresses = func() []string { out := queue; queue = nil; return out }

	now := time.Now()
	var held input.Held
	a.Update(held, now)
	// Without Start: the last row of the first screen is the menu.
	for range len(c.PeerList()) + len(a.actions()) - 1 {
		a.Press(input.Down)
	}
	a.Press(input.A)
	menu, ok := a.top().(*menuScreen)
	if !ok {
		t.Fatalf("%T", a.top())
	}
	for a.menu()[menu.list.sel] != "debug" {
		a.Press(input.Down)
	}
	a.Press(input.A)
	a.Press(input.A)
	queue = []string{"310=l", "400=?"}
	held[input.Start], held[input.Select] = true, true
	if !a.Update(held, now.Add(time.Second)) {
		t.Fatal("the test must not quit")
	}
	a.Update(input.Held{}, now.Add(time.Second+testIdle))
	report, ok := a.top().(*reportScreen)
	if !ok {
		t.Fatalf("%T", a.top())
	}
	u := a.reportURL("Button test", []string{"310=l"}, a.logLines(), 0)
	if strings.Contains(u, "192.168") || strings.Contains(u, "button+315") || !strings.Contains(u, "310%3Dl") {
		t.Fatal(u)
	}
	canvas := gfx.New()
	a.Draw(canvas, now.Add(time.Minute))
	if out := os.Getenv("PIXELBEAM_SHOTS"); out != "" {
		f, err := os.Create(filepath.Join(out, "report.png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		big := image.NewRGBA(image.Rect(0, 0, 640, 480))
		for y := range 480 {
			for x := range 640 {
				big.Set(x, y, canvas.At(x/2, y/2))
			}
		}
		png.Encode(f, big)
	}
	if report.picture == nil {
		t.Fatal("no code")
	}
}
