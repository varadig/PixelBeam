package ui

import (
	"context"
	"slices"
	"strings"
	"time"

	"pixelbeam/internal/transfer"
	"pixelbeam/internal/ui/gfx"
	"pixelbeam/internal/ui/input"
)

// busyScreen covers a slow request, which B gives up.
type busyScreen struct {
	text   string
	cancel context.CancelFunc
	giveUp func() // may be nil
}

// task is run behind a busyScreen; the result of a cancelled one is dropped.
func (a *App) task(text string, work func(context.Context) func(), giveUp func()) {
	ctx, cancel := context.WithCancel(a.ctx)
	s := &busyScreen{text, cancel, giveUp}
	a.push(s)
	a.run(func() func() {
		apply := work(ctx)
		return func() {
			if ctx.Err() != nil {
				return
			}
			cancel()
			a.remove(s)
			apply()
		}
	})
}

func (a *App) remove(s screen) {
	a.stack = slices.DeleteFunc(a.stack, func(x screen) bool { return x == s })
}

func (s *busyScreen) header(a *App) string { return "PixelBeam" }

func (s *busyScreen) footer(a *App) string { return a.hints("hCancel") }

func (s *busyScreen) press(a *App, b input.Button) {
	if b != input.B {
		return
	}
	s.cancel()
	a.remove(s)
	if s.giveUp != nil {
		s.giveUp()
	}
}

func (s *busyScreen) draw(a *App, c gfx.Canvas, now time.Time) bool {
	dots := strings.Repeat(".", int(now.UnixMilli()/400%4))
	paragraph(c, 12, 60, gfx.Width-24, s.text+dots, gfx.Regular)
	if st := a.backend.SaveStatus(); st.Active && st.Total > 0 {
		saveBar(c, 120, st)
	}
	return true
}

// stopScreen asks which transfers to stop.
type stopScreen struct {
	list list
	job  job
}

var stopItems = []string{"stopOne", "stopAll", "goOn"}

func (s *stopScreen) header(a *App) string { return a.tr("stopTitle") }

func (s *stopScreen) footer(a *App) string { return a.hints("hSelect", "hBack") }

func (s *stopScreen) items() *list { return &s.list }

func (s *stopScreen) press(a *App, b input.Button) {
	s.list.press(b, len(stopItems), len(stopItems), a.now)
	switch b {
	case input.A:
		switch stopItems[s.list.sel] {
		case "stopOne":
			a.stop(s.job)
		case "stopAll":
			a.backend.CancelAll()
			for _, j := range a.jobs() {
				if j.out && j.pending() {
					a.stop(j)
				}
			}
		}
		a.pop()
	case input.B:
		a.pop()
	}
}

func (s *stopScreen) draw(a *App, c gfx.Canvas, now time.Time) bool {
	c.Text(12, 30, gfx.Width-24, 0, s.job.title, gfx.Bold, gfx.Foreground)
	return s.list.draw(c, 56, len(stopItems)*rowH, len(stopItems), func(i int) row { return row{text: a.tr(stopItems[i])} }, now)
}

func (j job) pending() bool { return j.state <= transfer.Running }

func (a *App) stop(j job) {
	if j.out {
		a.backend.CancelUpload(j.peer, j.upload)
		return
	}
	a.backend.Cancel(j.id)
}
