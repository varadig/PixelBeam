package ui

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"pixelbeam/internal/config"
	"pixelbeam/internal/core"
	"pixelbeam/internal/discovery"
	"pixelbeam/internal/library"
	"pixelbeam/internal/server"
	"pixelbeam/internal/systems"
	"pixelbeam/internal/transfer"
	"pixelbeam/internal/ui/gfx"
	"pixelbeam/internal/ui/input"
)

const pageRows = bodyH / rowH

// ---- peers

type peersScreen struct {
	list      list
	lastIP    string
	searching bool // Bluetooth
}

// actions are the rows below the devices.
func (a *App) actions() []string {
	if a.backend.HasBluetooth() {
		return []string{"btSearch", "addIP", "menu"}
	}
	// The menu row is for devices where Start is not recognised.
	return []string{"addIP", "menu"}
}

func (s *peersScreen) searchBluetooth(a *App) {
	if s.searching {
		return
	}
	s.searching = true
	a.run(func() func() {
		n, err := a.backend.SearchBluetooth(a.ctx)
		return func() {
			s.searching = false
			switch {
			case err != nil:
				a.push(&errorScreen{err.Error()})
			case n == 0:
				a.notify(a.tr("btNone"))
			default:
				// A device already listed over the network does not change the list.
				a.notify(fmt.Sprintf("%s: %d", a.tr("btFound"), n))
			}
		}
	})
}

func (s *peersScreen) header(a *App) string { return "PixelBeam" }

func (s *peersScreen) footer(a *App) string { return a.hints("hSelect", "hQueue", "hMenu") }

func (s *peersScreen) press(a *App, b input.Button) {
	peers := a.backend.PeerList()
	actions := a.actions()
	s.list.press(b, len(peers)+len(actions), pageRows, a.now)
	if b != input.A {
		return
	}
	if s.list.sel < len(peers) {
		p := peers[s.list.sel]
		a.push(&directionScreen{peer: p})
		return
	}
	if actions[s.list.sel-len(peers)] == "btSearch" {
		s.searchBluetooth(a)
		return
	}
	if actions[s.list.sel-len(peers)] == "menu" {
		a.push(&menuScreen{})
		return
	}
	a.addByIP(s.lastIP, func(v string) { s.lastIP = v })
}

func (a *App) addByIP(value string, keep func(string)) {
	if value == "" && len(a.ips) > 0 {
		value = a.ips[0][:strings.LastIndex(a.ips[0], ".")+1]
	}
	a.push(newIPEditor(value, func(v string) {
		keep(v)
		a.run(func() func() {
			_, err := a.backend.AddPeer(a.ctx, v)
			return func() {
				if err != nil {
					a.push(&errorScreen{err.Error()})
				}
			}
		})
	}))
}

func (s *peersScreen) draw(a *App, c gfx.Canvas, now time.Time) bool {
	peers := a.backend.PeerList()
	actions := a.actions()
	n := len(peers) + len(actions)
	y := bodyTop
	searching := len(peers) == 0
	if searching {
		if len(a.ips) == 0 {
			y = paragraph(c, 12, y+20, gfx.Width-24, a.tr("noNetwork"), gfx.Regular)
		} else {
			dots := strings.Repeat(".", int(now.UnixMilli()/400%4))
			c.Text(12, y+22, gfx.Width-24, 0, a.tr("searching")+dots, gfx.Bold, gfx.Foreground)
			y = paragraph(c, 12, y+44, gfx.Width-24, a.tr("myIP")+": "+strings.Join(a.ips, ", "), gfx.Regular)
		}
		y += 6
	}
	scrolls := s.list.draw(c, y, bodyTop+a.body-y, n, func(i int) row {
		if i >= len(peers) {
			key := actions[i-len(peers)]
			if key == "btSearch" && s.searching {
				key = "btSearching"
			}
			return row{text: a.tr(key)}
		}
		p := peers[i]
		return row{
			icon: gfx.Device, iconColor: gfx.Accent, text: p.Name,
			right: fmt.Sprintf("%s · %d %s", via(p), p.Games, a.tr("games")),
		}
	}, now)
	return scrolls || searching || s.searching
}

// ---- direction

type directionScreen struct {
	list list
	peer discovery.Peer
}

func (s *directionScreen) header(a *App) string { return s.peer.Name + " · " + via(s.peer) }

func via(p discovery.Peer) string {
	if p.Bluetooth() {
		return "Bluetooth"
	}
	return "Wi-Fi"
}

func (s *directionScreen) footer(a *App) string { return a.hints("hSelect", "hBack", "hQueue") }

func (s *directionScreen) press(a *App, b input.Button) {
	s.list.press(b, 2, pageRows, a.now)
	switch b {
	case input.B:
		a.pop()
	case input.A:
		g := &systemsScreen{peer: s.peer, src: transfer.Source{URL: s.peer.URL()}, send: s.list.sel == 1}
		a.push(g)
		g.load(a)
	}
}

func (s *directionScreen) draw(a *App, c gfx.Canvas, now time.Time) bool {
	return s.list.draw(c, bodyTop, a.body, 2, func(i int) row {
		if i == 0 {
			return row{icon: gfx.Download, iconColor: gfx.Accent, text: a.tr("getFrom")}
		}
		return row{icon: gfx.Upload, iconColor: gfx.Accent, text: a.tr("sendTo")}
	}, now)
}

// ---- systems

type systemCount struct {
	id, name string
	games    []library.Game
}

type systemsScreen struct {
	list    list
	peer    discovery.Peer
	src     transfer.Source
	loading bool
	systems []systemCount
	send    bool // list our games, to send them
	theirs  map[string]bool
}

func (s *systemsScreen) load(a *App) {
	s.loading = true
	src := s.src
	a.run(func() func() {
		games, err := a.backend.RemoteGames(a.ctx, src)
		return func() { s.loaded(a, games, err) }
	})
}

func (s *systemsScreen) loaded(a *App, games []library.Game, err error) {
	// The user may have opened the queue or the menu meanwhile, or gone back.
	at := slices.Index(a.stack, screen(s))
	if at < 0 {
		return
	}
	s.loading = false
	switch {
	case errors.Is(err, core.ErrPIN):
		if at != len(a.stack)-1 {
			a.stack = a.stack[:at+1]
		}
		if s.src.PIN != "" {
			a.notify(a.tr("wrongPin"))
		}
		// Cancelling the editor leaves the peer's screen empty; B goes back.
		a.push(newEditor(a.tr("pinTitle"), "0123456789", "0000", func(pin string) {
			s.src.PIN = pin
			s.load(a)
		}))
	case err != nil:
		a.stack = append(a.stack[:at], &errorScreen{err.Error()})
	default:
		if s.send {
			s.theirs = map[string]bool{}
			for _, g := range games {
				s.theirs[core.Key(g)] = true
			}
			games = a.backend.Local()
		}
		index := map[string]int{}
		s.systems = nil
		for _, g := range games {
			i, ok := index[g.System]
			if !ok {
				i = len(s.systems)
				index[g.System] = i
				sys, _ := systems.Get(g.System)
				s.systems = append(s.systems, systemCount{id: g.System, name: sys.Name})
			}
			s.systems[i].games = append(s.systems[i].games, g)
		}
		slices.SortFunc(s.systems, func(x, y systemCount) int { return strings.Compare(x.name, y.name) })
	}
}

func (s *systemsScreen) header(a *App) string {
	if s.send {
		return a.tr("sendTo") + ": " + s.peer.Name
	}
	return s.peer.Name
}

func (s *systemsScreen) footer(a *App) string { return a.hints("hSelect", "hBack", "hQueue") }

func (s *systemsScreen) press(a *App, b input.Button) {
	s.list.press(b, len(s.systems), pageRows, a.now)
	switch {
	case b == input.B:
		a.pop()
	case b == input.A && s.list.sel < len(s.systems):
		a.push(&gamesScreen{peer: s.peer, src: s.src, send: s.send, theirs: s.theirs, system: s.systems[s.list.sel], offered: map[string]bool{}})
	}
}

func (s *systemsScreen) draw(a *App, c gfx.Canvas, now time.Time) bool {
	if s.loading || len(s.systems) == 0 {
		key := "empty"
		if s.loading {
			key = "loading"
		}
		c.Text(12, 50, gfx.Width-24, 0, a.tr(key), gfx.Regular, gfx.Muted)
		return false
	}
	return s.list.draw(c, bodyTop, a.body, len(s.systems), func(i int) row {
		x := s.systems[i]
		return row{icon: gfx.Folder, iconColor: gfx.Accent, text: x.name, right: fmt.Sprint(len(x.games))}
	}, now)
}

// ---- games

type gamesScreen struct {
	list    list
	src     transfer.Source
	system  systemCount
	missing bool
	peer    discovery.Peer
	send    bool
	theirs  map[string]bool // what the peer has, when sending
	offered map[string]bool
}

// owned holds the keys of the local games.
func (a *App) owned() map[string]bool {
	out := map[string]bool{}
	for _, g := range a.backend.Local() {
		out[core.Key(g)] = true
	}
	return out
}

// there holds what the receiving side already has.
func (s *gamesScreen) there(a *App) map[string]bool {
	if s.send {
		return s.theirs
	}
	return a.owned()
}

func (s *gamesScreen) visible(owned map[string]bool) []library.Game {
	if !s.missing {
		return s.system.games
	}
	var out []library.Game
	for _, g := range s.system.games {
		if !owned[core.Key(g)] {
			out = append(out, g)
		}
	}
	return out
}

func (s *gamesScreen) header(a *App) string {
	if s.missing {
		return s.system.name + " – " + a.tr("missingOnly")
	}
	return s.system.name
}

func (s *gamesScreen) footer(a *App) string {
	do := "hGet"
	if s.send {
		do = "hSend"
	}
	return a.hints(do, "hBack", "hQueue", "hFilter")
}

func (s *gamesScreen) press(a *App, b input.Button) {
	owned := s.there(a)
	games := s.visible(owned)
	s.list.press(b, len(games), s.rows(), a.now)
	switch b {
	case input.B:
		a.pop()
	case input.Y:
		s.missing = !s.missing
		s.list = list{moved: a.now}
	case input.A:
		if s.list.sel >= len(games) {
			return
		}
		g := games[s.list.sel]
		if owned[core.Key(g)] {
			key := "owned"
			if s.send {
				key = "theyHave"
			}
			a.notify(a.tr(key))
			return
		}
		if s.send {
			s.offer(a, g)
			return
		}
		a.backend.Enqueue(s.src, g)
		a.notify(a.tr("queued"))
	}
}

func (s *gamesScreen) offer(a *App, g library.Game) {
	s.offered[g.ID] = true
	a.notify(a.tr("offering"))
	peer, pin := s.peer, s.src.PIN
	a.run(func() func() {
		n, err := a.backend.Send(a.ctx, peer, pin, []string{g.ID})
		return func() {
			switch {
			case errors.Is(err, server.ErrDeclined):
				delete(s.offered, g.ID)
				a.notify(a.tr("declined"))
			case err != nil:
				delete(s.offered, g.ID)
				a.push(&errorScreen{err.Error()})
			case n == 0:
				a.notify(a.tr("theyHave"))
			default:
				a.notify(a.tr("sending"))
			}
		}
	})
}

func (s *gamesScreen) rows() int {
	if s.system.id == "arcade" {
		return pageRows - 1
	}
	return pageRows
}

func (s *gamesScreen) draw(a *App, c gfx.Canvas, now time.Time) bool {
	y := bodyTop
	if s.system.id == "arcade" {
		c.Icon(9, y+5, gfx.Warning, gfx.Accent)
		c.Text(23, y+3, gfx.Width-30, 0, a.tr("arcade"), gfx.Small, gfx.Muted)
		y += rowH
	}
	owned := s.there(a)
	games := s.visible(owned)
	if len(games) == 0 {
		c.Text(12, y+28, gfx.Width-24, 0, a.tr("allOwned"), gfx.Regular, gfx.Muted)
		return false
	}
	queued := map[string]bool{}
	for _, it := range a.backend.Items() {
		if it.State <= transfer.Running {
			queued[it.Game.ID] = true
		}
	}
	return s.list.draw(c, y, bodyTop+a.body-y, len(games), func(i int) row {
		g := games[i]
		r := row{text: g.Title, right: size(g.TotalSize)}
		switch {
		case owned[core.Key(g)]:
			r.icon, r.iconColor = gfx.Check, gfx.Good
		case s.send && s.offered[g.ID]:
			r.icon, r.iconColor = gfx.Upload, gfx.Accent
		case !s.send && queued[g.ID]:
			r.icon, r.iconColor = gfx.Download, gfx.Accent
		}
		return r
	}, now)
}

// ---- queue

type queueScreen struct{ list list }

func (s *queueScreen) header(a *App) string { return a.tr("queue") }

func (s *queueScreen) footer(a *App) string {
	if a.OpenFolder != nil {
		return a.hints("hRetry", "hBack", "hFolder")
	}
	return a.hints("hRetry", "hBack")
}

func (s *queueScreen) press(a *App, b input.Button) {
	jobs := a.jobs()
	s.list.press(b, len(jobs), 5, a.now)
	switch {
	case b == input.B || b == input.X:
		a.pop()
	case b == input.A && s.list.sel < len(jobs) && !jobs[s.list.sel].out:
		a.backend.Retry(jobs[s.list.sel].id)
	case b == input.Y && s.list.sel < len(jobs) && jobs[s.list.sel].dir != "":
		a.openFolder(jobs[s.list.sel].dir)
	}
}

func (s *queueScreen) draw(a *App, c gfx.Canvas, now time.Time) bool {
	jobs := a.jobs()
	if len(jobs) == 0 {
		c.Text(12, 50, gfx.Width-24, 0, a.tr("empty"), gfx.Regular, gfx.Muted)
		return false
	}
	const detailH = 56
	scrolls := s.list.draw(c, bodyTop, a.body-detailH, len(jobs), func(i int) row {
		j := jobs[i]
		r := row{icon: gfx.Download, iconColor: gfx.Muted, text: j.title}
		if j.out {
			r.icon = gfx.Upload
		}
		switch j.state {
		case transfer.Waiting:
			r.right = a.tr("waiting")
		case transfer.Running:
			r.iconColor = gfx.Accent
			r.right = fmt.Sprintf("%d%%", j.done*100/max(j.total, 1))
		case transfer.Done:
			r.iconColor, r.right = gfx.Good, a.tr("done")
		case transfer.Skipped:
			r.right = a.tr("skipped")
		case transfer.Failed:
			r.icon, r.iconColor, r.right = gfx.Warning, gfx.Bad, a.tr("failed")
		}
		return r
	}, now)

	j := jobs[min(s.list.sel, len(jobs)-1)]
	y := bodyTop + a.body - detailH + 4
	c.Fill(8, y, gfx.Width-16, 6, gfx.Selection)
	c.Fill(8, y, int((gfx.Width-16)*j.done/max(j.total, 1)), 6, gfx.Accent)
	line := size(j.done) + " / " + size(j.total)
	if j.state == transfer.Running && j.speed > 0 {
		line += fmt.Sprintf("  %s/s  %s: %s", size(int64(j.speed)), a.tr("left"), j.eta.Round(time.Second))
	}
	c.Text(8, y+10, gfx.Width-16, 0, line, gfx.Small, gfx.Foreground)
	if j.note != "" {
		paragraph(c, 8, y+25, gfx.Width-16, j.note, gfx.Small)
	}
	return scrolls || j.state == transfer.Running
}

// ---- offer

type offerScreen struct {
	offer offer
	list  list
	asked time.Time
}

func (s *offerScreen) header(a *App) string { return a.tr("incoming") }

func (s *offerScreen) footer(a *App) string { return a.hints("hSelect", "hBack") }

func (s *offerScreen) press(a *App, b input.Button) {
	s.list.press(b, 2, 2, a.now)
	// A press already on its way when the question popped up must not answer it.
	if (b != input.A && b != input.B) || a.now.Sub(s.asked) < 500*time.Millisecond {
		return
	}
	s.offer.answer <- b == input.A && s.list.sel == 0
	a.stack = slices.DeleteFunc(a.stack, func(x screen) bool { return x == screen(s) })
}

func (s *offerScreen) draw(a *App, c gfx.Canvas, now time.Time) bool {
	g := s.offer.games[0]
	c.Text(12, 28, gfx.Width-24, 0, s.offer.from+" "+a.tr("wantsToSend"), gfx.Regular, gfx.Muted)
	c.Text(12, 48, gfx.Width-24, 0, g.Title, gfx.Bold, gfx.Foreground)
	sys, _ := systems.Get(g.System)
	info := sys.Name + " · " + size(g.TotalSize)
	if n := len(s.offer.games) - 1; n > 0 {
		info += fmt.Sprintf("  +%d", n)
	}
	c.Text(12, 68, gfx.Width-24, 0, info, gfx.Small, gfx.Muted)
	scrolls := s.list.draw(c, 92, 2*rowH, 2, func(i int) row {
		if i == 0 {
			return row{text: a.tr("accept")}
		}
		return row{text: a.tr("decline")}
	}, now)
	paragraph(c, 12, 138, gfx.Width-24, a.tr("trustNote"), gfx.Small)
	return scrolls
}

// ---- conflict

type confirmScreen struct {
	ask  ask
	list list
}

var decisions = []struct {
	key string
	d   transfer.Decision
}{{"skip", transfer.Skip}, {"rename", transfer.Rename}, {"overwrite", transfer.Overwrite}}

func (s *confirmScreen) header(a *App) string { return a.tr("conflict") }

func (s *confirmScreen) footer(a *App) string { return a.hints("hSelect", "hBack") }

func (s *confirmScreen) press(a *App, b input.Button) {
	s.list.press(b, len(decisions), len(decisions), a.now)
	d := transfer.Skip
	switch b {
	case input.A:
		d = decisions[s.list.sel].d
	case input.B:
	default:
		return
	}
	s.ask.answer <- d
	// Another screen may have been opened on top of this one.
	a.stack = slices.DeleteFunc(a.stack, func(x screen) bool { return x == screen(s) })
}

func (s *confirmScreen) draw(a *App, c gfx.Canvas, now time.Time) bool {
	x := s.ask.conflict
	c.Text(12, 30, gfx.Width-24, 0, x.Game.Title, gfx.Bold, gfx.Foreground)
	c.Text(12, 52, gfx.Width-24, 0, fmt.Sprintf("%s: %s   %s: %s", a.tr("here"), size(x.Have), a.tr("there"), size(x.New)), gfx.Regular, gfx.Muted)
	return s.list.draw(c, 88, 3*rowH, len(decisions), func(i int) row { return row{text: a.tr(decisions[i].key)} }, now)
}

// ---- menu

type menuScreen struct{ list list }

var menuItems = []string{"name", "pinMode", "offers", "verify", "language", "rescan", "addIP", "info", "debug", "quit"}

func (a *App) menu() []string {
	items := slices.Clone(menuItems)
	if a.backend.HasBluetooth() {
		items = slices.Insert(items, slices.Index(items, "rescan"), "bluetooth")
	}
	if a.OpenFolder != nil && len(a.backend.Info().RomRoots) > 0 {
		items = slices.Insert(items, 0, "openFolder")
	}
	return items
}

func (a *App) openFolder(dir string) {
	if a.OpenFolder == nil {
		return
	}
	if err := a.OpenFolder(dir); err != nil {
		a.push(&errorScreen{err.Error()})
	}
}

func (s *menuScreen) header(a *App) string { return a.tr("menu") }

func (s *menuScreen) footer(a *App) string { return a.hints("hSelect", "hBack") }

const nameAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789 -_áéíóöőúüűÁÉÍÓÖŐÚÜŰ"

func (s *menuScreen) press(a *App, b input.Button) {
	items := a.menu()
	s.list.press(b, len(items), pageRows, a.now)
	if b == input.B || b == input.Start {
		a.pop()
		return
	}
	if b != input.A {
		return
	}
	switch items[s.list.sel] {
	case "openFolder":
		a.openFolder(a.backend.Info().RomRoots[0])
	case "name":
		a.push(newEditor(a.tr("name"), nameAlphabet, a.backend.Name(), func(v string) {
			a.save(func(c *config.Config) { c.DeviceName = v })
		}))
	case "pinMode":
		a.save(func(c *config.Config) { c.RequirePin = !c.RequirePin })
	case "offers":
		a.save(func(c *config.Config) {
			next := map[string]string{"ask": "always", "always": "never", "never": "ask"}[c.AcceptOffers]
			if next == "" {
				next = "always"
			}
			c.AcceptOffers = next
		})
	case "verify":
		a.save(func(c *config.Config) { c.Verify = !c.Verify })
	case "language":
		a.save(func(c *config.Config) {
			if c.Lang == "hu" {
				c.Lang = "en"
			} else {
				c.Lang = "hu"
			}
		})
	case "bluetooth":
		if err := a.backend.SetBluetooth(!a.backend.Config().Bluetooth); err != nil {
			a.push(&errorScreen{err.Error()})
		}
	case "rescan":
		a.run(func() func() {
			a.backend.Rescan()
			return func() { a.notify(a.tr("rescanned")) }
		})
	case "addIP":
		a.addByIP("", func(string) {})
	case "info":
		a.push(&infoScreen{})
	case "debug":
		a.push(&debugScreen{})
	case "quit":
		a.quit = true
	}
}

func (s *menuScreen) draw(a *App, c gfx.Canvas, now time.Time) bool {
	cfg := a.backend.Config()
	onOff := func(b bool) string {
		if b {
			return a.tr("on")
		}
		return a.tr("off")
	}
	items := a.menu()
	return s.list.draw(c, bodyTop, a.body, len(items), func(i int) row {
		r := row{text: a.tr(items[i])}
		switch items[i] {
		case "name":
			r.right = a.backend.Name()
		case "pinMode":
			r.right = onOff(cfg.RequirePin)
			if pin := a.backend.PIN(); pin != "" {
				r.right = "PIN: " + pin
			}
		case "offers":
			r.right = a.tr("offers_" + cfg.AcceptOffers)
		case "verify":
			r.right = onOff(cfg.Verify)
		case "bluetooth":
			r.right = onOff(cfg.Bluetooth)
		case "language":
			r.right = cfg.Lang
		}
		return r
	}, now)
}

func (a *App) save(change func(*config.Config)) {
	if err := a.backend.SetConfig(change); err != nil {
		a.push(&errorScreen{err.Error()})
	}
}

// ---- device info

type infoScreen struct{ list list }

func (s *infoScreen) header(a *App) string { return a.tr("info") }

func (s *infoScreen) footer(a *App) string { return a.hints("hBack", "hPage") }

func (a *App) infoLines() []string {
	p := a.backend.Info()
	out := []string{
		a.tr("osProfile") + ": " + p.OS.ID + " (" + p.OS.Name + ")",
		a.tr("devProfile") + ": " + p.Device.ID,
		"  " + p.Device.Name,
		fmt.Sprintf("%s: %d", a.tr("score"), p.Score),
		"IP: " + strings.Join(a.ips, ", "),
		a.tr("free") + ": " + size(int64(a.backend.FreeBytes())),
		a.tr("roots") + ":",
	}
	for _, r := range p.RomRoots {
		out = append(out, "  "+r)
	}
	if len(p.Warnings) > 0 {
		out = append(out, a.tr("warnings")+":")
		for _, w := range p.Warnings {
			out = append(out, "  "+w)
		}
	}
	return out
}

func (s *infoScreen) press(a *App, b input.Button) {
	s.list.press(b, len(a.infoLines()), pageRows, a.now)
	if b == input.B {
		a.pop()
	}
}

func (s *infoScreen) draw(a *App, c gfx.Canvas, now time.Time) bool {
	lines := a.infoLines()
	return s.list.draw(c, bodyTop, a.body, len(lines), func(i int) row { return row{text: lines[i]} }, now)
}

// ---- error

type errorScreen struct{ message string }

func (s *errorScreen) header(a *App) string { return a.tr("error") }

func (s *errorScreen) footer(a *App) string { return a.hints("hBack") }

func (s *errorScreen) press(a *App, b input.Button) {
	if b == input.A || b == input.B {
		a.pop()
	}
}

func (s *errorScreen) draw(a *App, c gfx.Canvas, _ time.Time) bool {
	c.Icon(12, 40, gfx.Warning, gfx.Bad)
	paragraph(c, 28, 37, gfx.Width-40, s.message, gfx.Regular)
	return false
}

func size(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}
