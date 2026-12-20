package ui

import (
	"strings"

	"pixelbeam/internal/ui/gfx"
	"pixelbeam/internal/ui/input"
)

// The footer hints double as buttons.
var hintButtons = map[string]input.Button{
	"hSelect": input.A, "hGet": input.A, "hSend": input.A, "hRetry": input.A, "hOK": input.A,
	"hCancel": input.B, "hStop": input.A, "hMark": input.A, "hDownload": input.Y, "hSendMarked": input.Y,
	"hAll": input.Select, "hOpen": input.Right,
	"hBack": input.B, "hQueue": input.X, "hDelete": input.X, "hMenu": input.Start,
	"hFilter": input.Y, "hFolder": input.Y, "hField": input.R,
	"hEnter": input.Start, "hEsc": input.B,
}

type hit struct {
	from, to int
	button   input.Button
}

// listed is a screen whose rows can be clicked.
type listed interface{ items() *list }

func (s *peersScreen) items() *list     { return &s.list }
func (s *directionScreen) items() *list { return &s.list }
func (s *systemsScreen) items() *list   { return &s.list }
func (s *gamesScreen) items() *list     { return &s.list }
func (s *queueScreen) items() *list     { return &s.list }
func (s *offerScreen) items() *list     { return &s.list }
func (s *confirmScreen) items() *list   { return &s.list }
func (s *menuScreen) items() *list      { return &s.list }
func (s *infoScreen) items() *list      { return &s.list }
func (s *savesScreen) items() *list     { return &s.list }
func (s *saveConfirm) items() *list     { return &s.list }

func (a *App) footerHits(c gfx.Canvas, footer string) {
	a.hits = a.hits[:0]
	x := 6
	for _, part := range strings.Split(footer, "  ") {
		w := c.TextWidth(part, gfx.Small)
		for key, b := range hintButtons {
			if a.tr(key) == part {
				a.hits = append(a.hits, hit{x, x + w, b})
				break
			}
		}
		x += w + c.TextWidth("  ", gfx.Small)
	}
}

// Hover selects the row under the pointer.
func (a *App) Hover(x, y int) bool {
	s, ok := a.top().(listed)
	if !ok || y >= bodyTop+a.body {
		return false
	}
	l := s.items()
	i, ok := l.at(y)
	if ok && i != l.sel {
		l.sel, l.moved, a.dirty = i, a.now, true
	}
	return ok
}

// Click handles the primary mouse button at a point of the logical screen.
func (a *App) Click(x, y int) {
	a.MouseDown(x, y)
	a.MouseUp()
}

// MouseUp ends a press of the primary button.
func (a *App) MouseUp() {
	if a.held.mouse {
		a.checkHold(false)
	}
}

// MouseDown is a press of the primary button; holding it on a row marks it.
func (a *App) MouseDown(x, y int) {
	switch {
	case a.now.Before(a.splashUntil):
	case y >= gfx.Height-footerH:
		for _, h := range a.hits {
			if x >= h.from && x < h.to {
				a.Press(h.button)
				return
			}
		}
	case y >= bodyTop+a.body:
		// The strip of the running transfer.
		a.Press(input.X)
	default:
		if e, ok := a.top().(*ipEditor); ok {
			e.click(a, x, y)
			a.dirty = true
		} else if e, ok := a.top().(*editor); ok {
			e.click(x, y)
			a.dirty = true
		} else if a.Hover(x, y) && !a.startHold(true) {
			a.Press(input.A)
		}
	}
}
