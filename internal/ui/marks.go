package ui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"pixelbeam/internal/library"
	"pixelbeam/internal/server"
	"pixelbeam/internal/ui/input"
)

const holdTime = 500 * time.Millisecond

// marks are the checked rows of the checkbox mode, by game or system id.
type marks map[string]bool

// markable is a list with a checkbox mode, entered by holding A on a row.
type markable interface {
	screen
	listed
	canHold() bool // not marking yet, and there is a row to mark
	hold(a *App)
}

type holding struct {
	screen markable // nil: nothing is held
	row    int
	since  time.Time
	mouse  bool
}

// startHold delays the A of a markable row until it is known to be short.
func (a *App) startHold(mouse bool) bool {
	s, ok := a.top().(markable)
	if !ok || a.now.Before(a.splashUntil) || !s.canHold() {
		return false
	}
	a.held = holding{s, s.items().sel, a.now, mouse}
	return true
}

// checkHold turns the held A into a short press or into the checkbox mode.
func (a *App) checkHold(down bool) {
	h := a.held
	switch {
	case h.screen == nil:
	case a.top() != screen(h.screen) || h.screen.items().sel != h.row:
		a.held = holding{}
	case !down:
		a.held = holding{}
		a.Press(input.A)
	case a.now.Sub(h.since) >= holdTime:
		a.held = holding{}
		h.screen.hold(a)
		a.dirty = true
	}
}

// offer proposes our games to the peer, in as many requests as the size of one
// allows. The receiver asks only about the first one.
func (a *App) offer(s *gamesScreen, games []library.Game) {
	const perOffer = 32 << 10 // bytes of ids; the server takes 64 KiB
	var batches [][]string
	room := 0
	for _, g := range games {
		if room < len(g.ID)+3 {
			batches, room = append(batches, nil), perOffer
		}
		batches[len(batches)-1] = append(batches[len(batches)-1], g.ID)
		room -= len(g.ID) + 3
		s.offered[g.ID] = true
	}
	peer, pin := s.peer, s.src.PIN
	forget := func(batches [][]string) {
		for _, ids := range batches {
			for _, id := range ids {
				delete(s.offered, id)
			}
		}
	}
	a.task(a.tr("offering"), func(ctx context.Context) func() {
		n, sent := 0, 0
		var err error
		for _, ids := range batches {
			var taken int
			if taken, err = a.backend.Send(ctx, peer, pin, ids); err != nil {
				break
			}
			n, sent = n+taken, sent+1
		}
		return func() {
			forget(batches[sent:])
			switch {
			case errors.Is(err, server.ErrDeclined):
				a.notify(a.tr("declined"))
			case err != nil:
				a.push(&errorScreen{err.Error()})
			case n == 0:
				a.notify(a.tr("theyHave"))
			default:
				a.notify(a.warnSaves(a.tr("sending")))
			}
		}
	}, func() { forget(batches) })
}

// take downloads or offers the games the receiving side does not have yet.
func (a *App) take(s *gamesScreen, games []library.Game) {
	there := s.there(a)
	games = slices.DeleteFunc(slices.Clone(games), func(g library.Game) bool { return !s.free(g, there) })
	if len(games) == 0 {
		key := "owned"
		if s.send {
			key = "theyHave"
		}
		a.notify(a.tr(key))
		return
	}
	if s.send {
		a.offer(s, games)
		return
	}
	var total int64
	for _, g := range games {
		a.backend.Enqueue(s.src, g)
		total += g.TotalSize
	}
	a.notify(a.warnSaves(fmt.Sprintf("%s: %d (%s)", a.tr("queued"), len(games), size(total))))
}
