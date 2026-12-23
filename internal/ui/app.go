// Package ui is the controller driven interface, independent of the display.
package ui

import (
	"context"
	"slices"
	"strings"
	"time"

	"pixelbeam/internal/config"
	"pixelbeam/internal/core"
	"pixelbeam/internal/discovery"
	"pixelbeam/internal/library"
	"pixelbeam/internal/netplay"
	"pixelbeam/internal/platform"
	"pixelbeam/internal/saves"
	"pixelbeam/internal/server"
	"pixelbeam/internal/transfer"
	"pixelbeam/internal/ui/gfx"
	"pixelbeam/internal/ui/input"
)

// Backend is implemented by core.Core.
type Backend interface {
	PeerList() []discovery.Peer
	AddPeer(ctx context.Context, addr string) (discovery.Peer, error)
	RemoteGames(ctx context.Context, src transfer.Source) ([]library.Game, error)
	Local() []library.Game
	Rescan()
	HasBluetooth() bool
	SearchBluetooth(ctx context.Context) (int, error)
	SetBluetooth(on bool) error
	Enqueue(src transfer.Source, g library.Game)
	Items() []transfer.Item
	Send(ctx context.Context, peer discovery.Peer, pin string, ids []string) (int, error)
	Uploads() []server.Upload
	LocalSaves() []saves.Set
	SaveStatus() core.SaveStatus
	RemoteSaves(ctx context.Context, src transfer.Source) ([]saves.Set, error)
	FetchSaves(ctx context.Context, src transfer.Source, sets []saves.Set) (server.SaveResult, error)
	SendSaves(ctx context.Context, peer discovery.Peer, pin string, sets []saves.Set) (server.SaveResult, error)
	CanPlay(peer discovery.Peer) bool
	PlayCores(ctx context.Context, src transfer.Source) ([]string, error)
	Invite(ctx context.Context, src transfer.Source, g library.Game, core string) (netplay.Session, error)
	WaitHost(ctx context.Context, s netplay.Session) error
	Answer(ctx context.Context, inv core.Invitation, yes bool) error
	Session(inv core.Invitation) (netplay.Session, error)
	PendingInvite() (core.Invitation, bool)
	CanBackground() bool
	Retry(id int)
	Cancel(id int)
	CancelAll()
	CancelUpload(peer, id string)
	Config() config.Config
	SetConfig(func(*config.Config)) error
	Name() string
	PIN() string
	IPs() []string
	FreeBytes() uint64
	Info() *platform.Platform
}

// screen is one page of the state machine; draw reports whether it animates.
type screen interface {
	press(a *App, b input.Button)
	draw(a *App, c gfx.Canvas, now time.Time) bool
	header(a *App) string
	footer(a *App) string
}

type App struct {
	backend Backend
	stack   []screen
	async   chan func()
	asks    chan ask
	offers  chan offer
	invites chan core.Invitation
	checked bool // the invitation left by the background service was looked for
	seen    map[string]bool // finished transfers already announced
	offered int             // batches of sent saves already announced
	body    int             // height available to the screen
	hits    []hit           // clickable hints of the footer
	held    holding

	// OpenFolder shows a folder in the file manager; nil where there is none.
	OpenFolder func(dir string) error
	// RawPresses drains the raw button codes; nil where they are not known.
	RawPresses func() []string
	Version    string
	Keyboard   bool // text can be typed
	order      sortOrder
	repeat     input.Repeater
	now        time.Time
	quit       bool
	launch     *netplay.Session

	ips        []string
	polled     time.Time
	drawn      time.Time
	dirty      bool
	animating  bool
	toast      string
	toastUntil time.Time
	ctx        context.Context

	splashUntil time.Time
}

type ask struct {
	conflict transfer.Conflict
	answer   chan transfer.Decision
}

func New(ctx context.Context, b Backend) *App {
	a := &App{backend: b, async: make(chan func(), 16), asks: make(chan ask), offers: make(chan offer), invites: make(chan core.Invitation, 1), seen: map[string]bool{}, body: bodyH, dirty: true, ctx: ctx}
	a.stack = []screen{&peersScreen{}}
	return a
}

// SetBackend is for construction: the backend needs Decide before it exists.
func (a *App) SetBackend(b Backend) { a.backend = b }

// Decide is called from the download worker; it waits for the user's answer.
func (a *App) Decide(ctx context.Context, c transfer.Conflict) transfer.Decision {
	q := ask{c, make(chan transfer.Decision, 1)}
	select {
	case a.asks <- q:
	case <-ctx.Done():
		return transfer.Skip
	}
	select {
	case d := <-q.answer:
		return d
	case <-ctx.Done():
		return transfer.Skip
	}
}

type offer struct {
	from   string
	games  []library.Game
	saves  []saves.Set // instead of games
	answer chan bool
	// withSaves: the saves of the games come along
	withSaves bool
	invite    *core.Invitation // instead of a transfer
	cancel    context.CancelFunc
	ctx       context.Context // done: nobody waits for the answer
}

// Accept is called by the server when a peer wants to send games.
func (a *App) Accept(ctx context.Context, from string, games []library.Game, withSaves bool) bool {
	return a.askOffer(ctx, offer{from: from, games: games, withSaves: withSaves})
}

// AcceptSaves is called by the server when a peer wants to send saves.
func (a *App) AcceptSaves(ctx context.Context, from string, sets []saves.Set) bool {
	return a.askOffer(ctx, offer{from: from, saves: sets})
}

func (a *App) askOffer(ctx context.Context, q offer) bool {
	q.answer, q.ctx = make(chan bool, 1), ctx
	select {
	case a.offers <- q:
	case <-ctx.Done():
		return false
	}
	select {
	case yes := <-q.answer:
		return yes
	case <-ctx.Done():
		return false
	}
}

func (a *App) push(s screen) { a.stack = append(a.stack, s) }

func (a *App) pop() {
	if len(a.stack) > 1 {
		a.stack = a.stack[:len(a.stack)-1]
	}
}

func (a *App) top() screen { return a.stack[len(a.stack)-1] }

func (a *App) tr(key string) string {
	i := 1
	if a.backend.Config().Lang == "hu" {
		i = 0
	}
	return texts[key][i]
}

func (a *App) hints(keys ...string) string {
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = a.tr(k)
	}
	return strings.Join(out, "  ")
}

func (a *App) notify(msg string) {
	a.toast, a.toastUntil, a.dirty = msg, a.now.Add(2*time.Second), true
}

// warnSaves adds to a notice that the saves go along.
func (a *App) warnSaves(msg string) string {
	if a.backend.Config().SavesWithGames {
		return msg + " + save state!"
	}
	return msg
}

// run does work off the UI thread; the returned function is applied on it.
func (a *App) run(work func() func()) {
	go func() {
		apply := work()
		select {
		case a.async <- apply:
		case <-a.ctx.Done():
		}
	}()
}

// Update advances the interface by one frame. It returns false to quit.
func (a *App) Update(held input.Held, now time.Time) bool {
	a.now = now
	for {
		select {
		case f := <-a.async:
			f()
			a.dirty = true
			continue
		case q := <-a.asks:
			a.push(&confirmScreen{ask: q})
			a.dirty = true
			continue
		case q := <-a.offers:
			a.push(&offerScreen{offer: q, asked: now})
			a.dirty = true
			continue
		case inv := <-a.invites:
			a.now = now
			a.ask(inv)
			a.dirty = true
			continue
		default:
		}
		break
	}
	if !a.checked && !now.Before(a.splashUntil) {
		a.checked = true
		if inv, ok := a.backend.PendingInvite(); ok {
			a.ask(inv)
		}
	}
	before := len(a.stack)
	a.stack = slices.DeleteFunc(a.stack, func(s screen) bool {
		o, ok := s.(*offerScreen)
		return ok && o.offer.ctx.Err() != nil
	})
	a.dirty = a.dirty || len(a.stack) != before
	_, testing := a.top().(*buttonTest)
	if held[input.Start] && held[input.Select] && !testing {
		return false
	}
	// A release is handled before the new presses, which may move the selection.
	down := held[input.A] || a.held.mouse
	if !down {
		a.checkHold(false)
	}
	for _, b := range a.repeat.Update(held, now) {
		if b == input.A && a.startHold(false) {
			continue
		}
		a.Press(b)
	}
	if down {
		a.checkHold(true)
	}
	if t, ok := a.top().(ticker); ok {
		t.tick(a, now)
	}
	if now.Sub(a.polled) >= 500*time.Millisecond {
		a.polled, a.ips, a.dirty = now, a.backend.IPs(), true
		a.announce()
		a.announceSaves()
	}
	return !a.quit
}

// Press handles one button.
func (a *App) Press(b input.Button) {
	if a.now.Before(a.splashUntil) {
		return
	}
	a.dirty = true
	_, asking := a.top().(*confirmScreen)
	_, editing := a.top().(*editor)
	_, typingIP := a.top().(*ipEditor)
	_, offered := a.top().(*offerScreen)
	_, testing := a.top().(*buttonTest)
	_, busy := a.top().(*busyScreen)
	switch {
	case testing || asking || editing || typingIP || offered || busy:
	case b == input.X:
		if _, ok := a.top().(*queueScreen); !ok {
			a.push(&queueScreen{})
		}
		return
	case b == input.Start:
		if _, ok := a.top().(*menuScreen); !ok {
			a.push(&menuScreen{})
		}
		return
	}
	a.top().press(a, b)
}

// NeedsDraw limits the redraws to changes, and to 15 per second while
// something moves.
func (a *App) NeedsDraw(now time.Time) bool {
	return a.dirty || (a.animating && now.Sub(a.drawn) >= time.Second/15)
}

func (a *App) Draw(c gfx.Canvas, now time.Time) {
	a.now, a.drawn, a.dirty = now, now, false
	if now.Before(a.splashUntil) {
		c.Picture(SplashImage())
		a.animating = true
		return
	}
	c.Fill(0, 0, gfx.Width, gfx.Height, gfx.Background)
	s := a.top()
	j, rest, busy := current(a.jobs())
	a.body = bodyH
	saving := a.backend.SaveStatus()
	// The busy screen draws its own bar.
	_, waiting := s.(*busyScreen)
	showSaves := saving.Active && !waiting
	if busy || showSaves {
		a.body -= stripH
	}
	a.animating = s.draw(a, c, now)
	if _, full := s.(*reportScreen); full {
		return
	}

	c.Fill(0, 0, gfx.Width, headerH, gfx.Panel)
	ip := ""
	if len(a.ips) > 0 {
		ip = a.ips[0]
	}
	ipWidth := c.TextWidth(ip, gfx.Small)
	c.Text(gfx.Width-ipWidth-6, 4, ipWidth+2, 0, ip, gfx.Small, gfx.Muted)
	room := gfx.Width - ipWidth - 18
	c.Text(6, 3, room, 0, s.header(a), gfx.Bold, gfx.Accent)

	switch {
	case showSaves:
		a.saveStrip(c, saving)
		a.animating = true
	case busy:
		a.strip(c, j, rest)
		a.animating = true
	}

	c.Fill(0, gfx.Height-footerH, gfx.Width, footerH, gfx.Panel)
	footer := s.footer(a)
	a.footerHits(c, footer)
	c.Text(6, gfx.Height-footerH+3, gfx.Width-12, 0, footer, gfx.Small, gfx.Muted)

	if a.toast != "" && now.Before(a.toastUntil) {
		w := min(c.TextWidth(a.toast, gfx.Regular), gfx.Width-32)
		x, y := (gfx.Width-w)/2, gfx.Height-footerH-stripH-28
		c.Fill(x-10, y-5, w+20, 25, gfx.Accent)
		c.Text(x, y, w, 0, a.toast, gfx.Regular, gfx.Background)
		a.animating = true
	}
}

// paragraph wraps s at word boundaries and returns the y below it.
func paragraph(c gfx.Canvas, x, y, width int, s string, f gfx.Font) int {
	line := ""
	flush := func() {
		c.Text(x, y, width, 0, line, f, gfx.Muted)
		y += 16
	}
	for _, word := range strings.Fields(s) {
		if line != "" && c.TextWidth(line+" "+word, f) > width {
			flush()
			line = ""
		}
		line = strings.TrimSpace(line + " " + word)
	}
	flush()
	return y
}
