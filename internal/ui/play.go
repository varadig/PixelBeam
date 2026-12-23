package ui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"pixelbeam/internal/core"
	"pixelbeam/internal/library"
	"pixelbeam/internal/netplay"
	"pixelbeam/internal/server"
	"pixelbeam/internal/systems"
	"pixelbeam/internal/transfer"
	"pixelbeam/internal/ui/gfx"
	"pixelbeam/internal/ui/input"
)

// Invited is called by the server when a peer invites us to a game. The user is
// asked on the interface; the answer goes back by a call of its own.
func (a *App) Invited(inv core.Invitation) error {
	select {
	case a.invites <- inv:
		return nil
	default:
		return server.ErrBusy
	}
}

// ask puts the question of an invitation on the screen.
func (a *App) ask(inv core.Invitation) {
	ctx, cancel := context.WithDeadline(a.ctx, inv.Expires)
	a.push(&offerScreen{offer: offer{from: inv.From, invite: &inv, ctx: ctx, cancel: cancel}, asked: a.now})
}

// Notice shows why the last game did not start, once the splash is over.
func (a *App) Notice(key, detail string) {
	msg := a.tr(key)
	if detail != "" {
		msg += ": " + detail
	}
	a.push(&errorScreen{msg})
}

// Launch is the game to start once the interface has quit; nil: just quit.
func (a *App) Launch() *netplay.Session { return a.launch }

func (a *App) start(s netplay.Session) { a.launch, a.quit = &s, true }

// transferring: starting a game ends the program, and the transfers with it.
func (a *App) transferring() bool {
	return a.backend.SaveStatus().Active || slices.ContainsFunc(a.jobs(), job.pending)
}

// join says yes and waits for the game of the device that invited us.
func (a *App) join(inv core.Invitation) {
	a.task(a.tr("playWaitHost"), func(ctx context.Context) func() {
		var s netplay.Session
		err := a.backend.Answer(ctx, inv, true)
		if err == nil {
			s, err = a.backend.Session(inv)
		}
		if err == nil {
			err = a.backend.WaitHost(ctx, s)
		}
		return func() {
			if err != nil {
				a.push(&errorScreen{err.Error()})
				return
			}
			a.start(s)
		}
	}, nil)
}

// playable keeps our games that the peer has too and a shared core can run.
func playable(mine []library.Game, theirs map[string]bool, shared []string) []library.Game {
	return slices.DeleteFunc(slices.Clone(mine), func(g library.Game) bool {
		return !theirs[core.Key(g)] || len(netplay.Common(g.System, shared, shared)) == 0
	})
}

// invite asks which core to use if there is a choice.
func (a *App) invite(s *gamesScreen, g library.Game) {
	if a.transferring() {
		a.notify(a.tr("playBusy"))
		return
	}
	list := netplay.Common(g.System, s.play, s.play)
	if len(list) == 1 {
		a.sendInvite(s.src, g, list[0])
		return
	}
	a.push(&coreScreen{src: s.src, game: g, cores: list})
}

func (a *App) sendInvite(src transfer.Source, g library.Game, name string) {
	a.task(a.tr("playInviting"), func(ctx context.Context) func() {
		s, err := a.backend.Invite(ctx, src, g, name)
		return func() {
			switch {
			case err == nil:
				a.start(s)
			case errors.Is(err, server.ErrDeclined):
				a.notify(a.tr("declined"))
			case errors.Is(err, server.ErrOtherGame):
				a.push(&errorScreen{a.tr("playOtherGame")})
			case errors.Is(err, server.ErrBusy):
				a.notify(a.tr("playPeerBusy"))
			default:
				a.push(&errorScreen{err.Error()})
			}
		}
	}, nil)
}

type coreScreen struct {
	list  list
	src   transfer.Source
	game  library.Game
	cores []string
}

func (s *coreScreen) items() *list { return &s.list }

func (s *coreScreen) header(a *App) string { return a.tr("playCore") }

func (s *coreScreen) footer(a *App) string { return a.hints("hSelect", "hBack") }

func (s *coreScreen) press(a *App, b input.Button) {
	s.list.press(b, len(s.cores), 5, a.now)
	switch b {
	case input.B:
		a.pop()
	case input.A:
		a.sendInvite(s.src, s.game, s.cores[s.list.sel])
	}
}

func (s *coreScreen) draw(a *App, c gfx.Canvas, now time.Time) bool {
	c.Text(12, 30, gfx.Width-24, 0, s.game.Title, gfx.Bold, gfx.Foreground)
	scrolls := s.list.draw(c, 56, 4*rowH, len(s.cores), func(i int) row { return row{text: strings.ReplaceAll(s.cores[i], "_", " ")} }, now)
	paragraph(c, 12, 138, gfx.Width-24, a.tr("playCoreNote"), gfx.Small)
	return scrolls
}

func (s *offerScreen) drawPlay(a *App, c gfx.Canvas, now time.Time) bool {
	inv := s.offer.invite
	sys, _ := systems.Get(inv.System)
	c.Text(12, 28, gfx.Width-24, 0, s.offer.from+" "+a.tr("wantsToPlay"), gfx.Regular, gfx.Muted)
	c.Text(12, 48, gfx.Width-24, 0, inv.Title, gfx.Bold, gfx.Foreground)
	c.Text(12, 68, gfx.Width-24, 0, sys.Name, gfx.Small, gfx.Muted)
	scrolls := s.drawAnswers(a, c, now)
	paragraph(c, 12, 138, gfx.Width-24, a.tr("playNote"), gfx.Small)
	return scrolls
}
