package ui

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"path"
	"slices"
	"strings"
	"time"

	"pixelbeam/internal/config"
	"pixelbeam/internal/core"
	"pixelbeam/internal/discovery"
	"pixelbeam/internal/library"
	"pixelbeam/internal/systems"
	"pixelbeam/internal/transfer"
	"pixelbeam/internal/ui/gfx"
	"pixelbeam/internal/ui/input"
)

const pageRows = bodyH / rowH

// ---- peers

type peersScreen struct {
	list   list
	lastIP string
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
	a.task(a.tr("btSearching"), func(ctx context.Context) func() {
		n, err := a.backend.SearchBluetooth(ctx)
		return func() {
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
	}, nil)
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
		a.task(a.tr("connecting"), func(ctx context.Context) func() {
			_, err := a.backend.AddPeer(ctx, v)
			return func() {
				if err != nil {
					a.push(&errorScreen{err.Error()})
				}
			}
		}, nil)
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
			return row{text: a.tr(actions[i-len(peers)])}
		}
		p := peers[i]
		return row{
			icon: gfx.Device, iconColor: gfx.Accent, text: p.Name,
			right: fmt.Sprintf("%s · %d %s", via(p), p.Games, a.tr("games")),
		}
	}, now)
	return scrolls || searching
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
	rows := s.rows(a)
	s.list.press(b, len(rows), pageRows, a.now)
	switch b {
	case input.B:
		a.pop()
	case input.A:
		src := transfer.Source{URL: s.peer.URL()}
		switch key := rows[s.list.sel]; key {
		case "playTogether":
			g := &systemsScreen{peer: s.peer, src: src, send: true, playing: true}
			a.push(g)
			g.load(a)
		case "backupSaves":
			g := &savesScreen{peer: s.peer, src: src, send: true}
			g.transfer(a, a.backend.LocalSaves)
		case "getSaves", "sendSaves":
			g := &savesScreen{peer: s.peer, src: src, send: key == "sendSaves"}
			a.push(g)
			g.load(a)
		default:
			g := &systemsScreen{peer: s.peer, src: src, send: key == "sendTo"}
			a.push(g)
			g.load(a)
		}
	}
}

func (s *directionScreen) rows(a *App) []string {
	rows := []string{"getFrom", "sendTo", "getSaves", "sendSaves"}
	// The server's beacon names its device profile.
	if s.peer.Device == "server" {
		rows = slices.Insert(rows, 2, "backupSaves")
	}
	if a.backend.CanPlay(s.peer) {
		rows = append(rows, "playTogether")
	}
	return rows
}

func (s *directionScreen) draw(a *App, c gfx.Canvas, now time.Time) bool {
	rows := s.rows(a)
	return s.list.draw(c, bodyTop, a.body, len(rows), func(i int) row {
		icon := gfx.Download
		if rows[i] == "sendTo" || rows[i] == "sendSaves" || rows[i] == "backupSaves" {
			icon = gfx.Upload
		}
		if rows[i] == "playTogether" {
			icon = gfx.Device
		}
		return row{icon: icon, iconColor: gfx.Accent, text: a.tr(rows[i])}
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
	playing bool // list the games both have, to play together
	play    []string
	theirs  map[string]bool
	marked  marks // nil: not marking
	cancel  context.CancelFunc
}

func (s *systemsScreen) canHold() bool { return !s.playing && s.marked == nil && !s.loading && len(s.systems) > 0 }

func (s *systemsScreen) hold(a *App) { s.marked = marks{s.systems[s.list.sel].id: true} }

func (s *systemsScreen) load(a *App) {
	s.loading = true
	src := s.src
	ctx, cancel := context.WithCancel(a.ctx)
	s.cancel = cancel
	a.run(func() func() {
		defer cancel()
		games, err := a.backend.RemoteGames(ctx, src)
		var play []string
		if err == nil && s.playing {
			play, err = a.backend.PlayCores(ctx, src)
		}
		return func() {
			s.play = play
			s.loaded(a, games, err)
		}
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
			if s.playing {
				// The check marks of a transfer mean nothing here.
				games, s.theirs = playable(games, s.theirs, s.play), map[string]bool{}
			}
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
	if s.marked != nil {
		return fmt.Sprintf("%s: %d", a.tr("marked"), len(s.marked))
	}
	if s.playing {
		return a.tr("playTogether") + ": " + s.peer.Name
	}
	if s.send {
		return a.tr("sendTo") + ": " + s.peer.Name
	}
	return s.peer.Name
}

func (s *systemsScreen) footer(a *App) string {
	switch {
	case s.loading:
		return a.hints("hCancel")
	case s.playing:
		return a.hints("hSelect", "hBack")
	case s.marked == nil:
		return a.hints("hSelect", "hHold", "hBack", "hQueue")
	case s.send:
		return a.hints("hMark", "hSendMarked", "hAll", "hCancel")
	}
	return a.hints("hMark", "hDownload", "hAll", "hCancel")
}

// pressMarking handles the buttons of the checkbox mode.
func (s *systemsScreen) pressMarking(a *App, b input.Button) {
	switch b {
	case input.B:
		s.marked = nil
	case input.A:
		id := s.systems[s.list.sel].id
		if s.marked[id] {
			delete(s.marked, id)
		} else {
			s.marked[id] = true
		}
	case input.Select:
		if len(s.marked) == len(s.systems) {
			clear(s.marked)
			return
		}
		for _, x := range s.systems {
			s.marked[x.id] = true
		}
	case input.Y:
		var games []library.Game
		for _, x := range s.systems {
			if s.marked[x.id] {
				games = append(games, x.games...)
			}
		}
		if len(games) == 0 {
			a.notify(a.tr("noneMarked"))
			return
		}
		a.take(&gamesScreen{peer: s.peer, src: s.src, send: s.send, theirs: s.theirs, offered: map[string]bool{}}, games)
		s.marked = nil
	}
}

func (s *systemsScreen) press(a *App, b input.Button) {
	s.list.press(b, len(s.systems), pageRows, a.now)
	switch {
	case s.marked != nil:
		s.pressMarking(a, b)
	case b == input.B:
		if s.loading {
			s.cancel()
		}
		a.pop()
	case b == input.A && s.list.sel < len(s.systems):
		a.push(&gamesScreen{peer: s.peer, src: s.src, send: s.send, theirs: s.theirs, play: s.play, system: s.systems[s.list.sel], offered: map[string]bool{}})
	}
}

func (s *systemsScreen) draw(a *App, c gfx.Canvas, now time.Time) bool {
	if s.loading || len(s.systems) == 0 {
		key := "empty"
		if s.playing {
			key = "playNone"
			if len(s.play) == 0 {
				key = "playNoCores"
			}
		}
		if s.loading {
			key = "loading"
		}
		paragraph(c, 12, 50, gfx.Width-24, a.tr(key), gfx.Regular)
		return false
	}
	return s.list.draw(c, bodyTop, a.body, len(s.systems), func(i int) row {
		x := s.systems[i]
		r := row{icon: gfx.Folder, iconColor: gfx.Accent, text: x.name, right: fmt.Sprint(len(x.games))}
		if s.marked != nil {
			r.icon, r.iconColor = box(s.marked[x.id])
		}
		return r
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
	play    []string // cores both have, when choosing a game to play

	dir    string // the subfolder shown, "" for the system folder
	marked marks  // nil: not marking; shared with the subfolders opened while marking
	// marking was started on this screen, so B cancels it instead of going back
	markRoot bool

	filter  filter
	shown   []library.Game
	entries []entry
	key     visibleKey
	cached  bool
}

// free tells whether the receiving side still lacks the game.
func (s *gamesScreen) free(g library.Game, there map[string]bool) bool {
	return !there[core.Key(g)] && !(s.send && s.offered[g.ID])
}

// under returns the games of a row that can be marked.
func (s *gamesScreen) under(e entry, there map[string]bool) []library.Game {
	if e.up {
		return nil
	}
	games := e.games
	if e.folder == "" {
		games = []library.Game{e.game}
	}
	return slices.DeleteFunc(slices.Clone(games), func(g library.Game) bool { return !s.free(g, there) })
}

// toggle marks the games, or unmarks them if all are marked already.
func (s *gamesScreen) toggle(games []library.Game) {
	all := !slices.ContainsFunc(games, func(g library.Game) bool { return !s.marked[g.ID] })
	for _, g := range games {
		if all {
			delete(s.marked, g.ID)
		} else {
			s.marked[g.ID] = true
		}
	}
}

func (s *gamesScreen) canHold() bool {
	return s.play == nil && s.marked == nil && s.list.sel < len(s.entries) && !s.entries[s.list.sel].up
}

func (s *gamesScreen) hold(a *App) {
	s.marked, s.markRoot = marks{}, true
	s.toggle(s.under(s.entries[s.list.sel], s.there(a)))
}

func (s *gamesScreen) open(a *App, folder string) {
	child := *s
	child.dir, child.list, child.cached, child.markRoot = folder, list{moved: a.now}, false, false
	a.push(&child)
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

func (s *gamesScreen) header(a *App) string {
	if s.marked != nil {
		return fmt.Sprintf("%s: %d", a.tr("marked"), len(s.marked))
	}
	out := s.system.name
	if s.dir != "" {
		out += "/" + s.dir
	}
	if s.missing {
		out += " – " + a.tr("missingOnly")
	}
	if s.filter != (filter{}) {
		out += " – " + a.tr("filtered")
	}
	return out
}

func (s *gamesScreen) footer(a *App) string {
	do, marked := "hGet", "hDownload"
	if s.send {
		do, marked = "hSend", "hSendMarked"
	}
	if s.play != nil {
		return a.hints("hPlay", "hBack", "hFilter")
	}
	if s.marked == nil {
		return a.hints(do, "hHold", "hBack", "hFilter")
	}
	if slices.ContainsFunc(s.entries, func(e entry) bool { return e.folder != "" }) {
		return a.hints("hMark", "hOpen", marked, "hAll", "hCancel")
	}
	return a.hints("hMark", marked, "hAll", "hCancel")
}

func (s *gamesScreen) press(a *App, b input.Button) {
	there := s.there(a)
	s.visible(there, a.order)
	s.list.press(b, len(s.entries), s.page(), a.now)
	var e *entry
	if s.list.sel < len(s.entries) {
		e = &s.entries[s.list.sel]
	}
	if e != nil && e.up && b == input.A {
		a.pop()
		return
	}
	if s.marked != nil {
		s.pressMarking(a, b, e, there)
		return
	}
	switch b {
	case input.B:
		a.pop()
	case input.Y:
		a.push(&viewScreen{games: s})
	case input.A:
		switch {
		case e == nil:
		case e.folder != "":
			s.open(a, e.folder)
		case s.play != nil:
			a.invite(s, e.game)
		case there[core.Key(e.game)]:
			key := "owned"
			if s.send {
				key = "theyHave"
			}
			a.notify(a.tr(key))
		case s.send:
			a.offer(s, []library.Game{e.game})
		default:
			a.backend.Enqueue(s.src, e.game)
			a.notify(a.warnSaves(a.tr("queued")))
		}
	}
}

func (s *gamesScreen) pressMarking(a *App, b input.Button, e *entry, there map[string]bool) {
	switch b {
	case input.B:
		if s.markRoot {
			s.marked, s.markRoot = nil, false
		} else {
			a.pop()
		}
	case input.A:
		if e != nil {
			s.toggle(s.under(*e, there))
		}
	case input.Right:
		if e != nil && e.folder != "" {
			s.open(a, e.folder)
		}
	case input.Select:
		var all []library.Game
		for _, e := range s.entries {
			all = append(all, s.under(e, there)...)
		}
		s.toggle(all)
	case input.Y:
		var games []library.Game
		for _, g := range s.system.games {
			if s.marked[g.ID] {
				games = append(games, g)
			}
		}
		if len(games) == 0 {
			a.notify(a.tr("noneMarked"))
			return
		}
		a.take(s, games)
		// Back to where the marking started; every screen on the way leaves the mode.
		for {
			x, ok := a.top().(*gamesScreen)
			if !ok {
				return
			}
			root := x.markRoot
			x.marked, x.markRoot = nil, false
			if root {
				return
			}
			a.pop()
		}
	}
}

func (s *gamesScreen) page() int {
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
	s.visible(owned, a.order)
	if len(s.entries) == 1 {
		key := "allOwned"
		if s.filter != (filter{}) {
			key = "noMatch"
		}
		c.Text(12, y+rowH+28, gfx.Width-24, 0, a.tr(key), gfx.Regular, gfx.Muted)
	}
	queued := map[string]bool{}
	for _, it := range a.backend.Items() {
		if it.State <= transfer.Running {
			queued[it.Game.ID] = true
		}
	}
	return s.list.draw(c, y, bodyTop+a.body-y, len(s.entries), func(i int) row {
		e := s.entries[i]
		if e.up {
			return row{icon: gfx.Folder, iconColor: gfx.Accent, text: ".."}
		}
		if e.folder != "" {
			r := row{icon: gfx.Folder, iconColor: gfx.Accent, text: path.Base(e.folder) + "/", right: fmt.Sprint(len(e.games))}
			if s.marked != nil {
				free := s.under(e, owned)
				n := 0
				for _, g := range free {
					if s.marked[g.ID] {
						n++
					}
				}
				switch {
				case len(free) == 0:
					r.icon, r.iconColor = gfx.Check, gfx.Muted
				case n > 0 && n < len(free):
					r.icon, r.iconColor = gfx.BoxPart, gfx.Accent
				default:
					r.icon, r.iconColor = box(n > 0)
				}
			}
			return r
		}
		g := e.game
		r := row{text: g.Title, right: size(g.TotalSize)}
		if a.order.by == byExt {
			r.right = ext(g) + " · " + r.right
		}
		switch {
		case owned[core.Key(g)]:
			r.icon, r.iconColor = gfx.Check, gfx.Good
		case s.send && s.offered[g.ID]:
			r.icon, r.iconColor = gfx.Upload, gfx.Accent
		case !s.send && queued[g.ID]:
			r.icon, r.iconColor = gfx.Download, gfx.Accent
		}
		if s.marked != nil {
			switch {
			case owned[core.Key(g)]:
				r.iconColor = gfx.Muted
			case s.free(g, owned):
				r.icon, r.iconColor = box(s.marked[g.ID])
			}
		}
		return r
	}, now)
}

func box(on bool) (gfx.Icon, color.RGBA) {
	if on {
		return gfx.BoxOn, gfx.Accent
	}
	return gfx.Box, gfx.Muted
}

// ---- queue

type queueScreen struct{ list list }

func (s *queueScreen) header(a *App) string { return a.tr("queue") }

func (s *queueScreen) footer(a *App) string {
	do := "hRetry"
	if jobs := a.jobs(); s.list.sel < len(jobs) && jobs[s.list.sel].pending() {
		do = "hStop"
	}
	if a.OpenFolder != nil {
		return a.hints(do, "hBack", "hFolder")
	}
	return a.hints(do, "hBack")
}

func (s *queueScreen) press(a *App, b input.Button) {
	jobs := a.jobs()
	s.list.press(b, len(jobs), 5, a.now)
	switch {
	case b == input.B || b == input.X:
		a.pop()
	case b == input.A && s.list.sel < len(jobs) && jobs[s.list.sel].pending():
		a.push(&stopScreen{job: jobs[s.list.sel]})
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
		case transfer.Canceled:
			r.right = a.tr("canceled")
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

func (s *offerScreen) header(a *App) string {
	if s.offer.invite != nil {
		return a.tr("playTogether")
	}
	return a.tr("incoming")
}

func (s *offerScreen) footer(a *App) string { return a.hints("hSelect", "hBack") }

func (s *offerScreen) press(a *App, b input.Button) {
	s.list.press(b, 2, 2, a.now)
	// A press already on its way when the question popped up must not answer it.
	if (b != input.A && b != input.B) || a.now.Sub(s.asked) < 500*time.Millisecond {
		return
	}
	yes := b == input.A && s.list.sel == 0
	if inv := s.offer.invite; inv != nil {
		if yes && a.transferring() {
			a.notify(a.tr("playBusy"))
			return
		}
		s.offer.cancel()
		a.stack = slices.DeleteFunc(a.stack, func(x screen) bool { return x == screen(s) })
		if yes {
			a.join(*inv)
		} else {
			go a.backend.Answer(a.ctx, *inv, false)
		}
		return
	}
	s.offer.answer <- yes
	a.stack = slices.DeleteFunc(a.stack, func(x screen) bool { return x == screen(s) })
}

func (s *offerScreen) draw(a *App, c gfx.Canvas, now time.Time) bool {
	if s.offer.invite != nil {
		return s.drawPlay(a, c, now)
	}
	title, system, total, n := "", "", int64(0), 0
	if sets := s.offer.saves; len(sets) > 0 {
		title, system, total, n = sets[0].Name, sets[0].System, saveSize(sets[0]), len(sets)-1
	} else {
		g := s.offer.games[0]
		title, system, total, n = g.Title, g.System, g.TotalSize, len(s.offer.games)-1
	}
	wants := "wantsToSend"
	if len(s.offer.saves) > 0 {
		wants = "savesFrom"
	}
	c.Text(12, 28, gfx.Width-24, 0, s.offer.from+" "+a.tr(wants), gfx.Regular, gfx.Muted)
	c.Text(12, 48, gfx.Width-24, 0, title, gfx.Bold, gfx.Foreground)
	sys, _ := systems.Get(system)
	info := sys.Name + " · " + size(total)
	if n > 0 {
		info += fmt.Sprintf("  +%d", n)
	}
	c.Text(12, 68, gfx.Width-24, 0, info, gfx.Small, gfx.Muted)
	if s.offer.withSaves {
		c.Text(12, 80, gfx.Width-24, 0, a.tr("withSavesOffer"), gfx.Small, gfx.Accent)
	}
	scrolls := s.drawAnswers(a, c, now)
	paragraph(c, 12, 138, gfx.Width-24, a.tr("trustNote"), gfx.Small)
	return scrolls
}

func (s *offerScreen) drawAnswers(a *App, c gfx.Canvas, now time.Time) bool {
	return s.list.draw(c, 92, 2*rowH, 2, func(i int) row {
		if i == 0 {
			return row{text: a.tr("accept")}
		}
		return row{text: a.tr("decline")}
	}, now)
}

// ---- conflict

type confirmScreen struct {
	ask  ask
	list list
}

var decisions = []struct {
	key string
	d   transfer.Decision
}{{"skip", transfer.Skip}, {"rename", transfer.Rename}, {"overwrite", transfer.Overwrite}, {"stopAll", transfer.Skip}}

func (s *confirmScreen) header(a *App) string { return a.tr("conflict") }

func (s *confirmScreen) footer(a *App) string { return a.hints("hSelect", "hBack") }

func (s *confirmScreen) press(a *App, b input.Button) {
	s.list.press(b, len(decisions), len(decisions), a.now)
	d := transfer.Skip
	switch b {
	case input.A:
		d = decisions[s.list.sel].d
		if decisions[s.list.sel].key == "stopAll" {
			a.backend.CancelAll()
		}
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
	return s.list.draw(c, 88, len(decisions)*rowH, len(decisions), func(i int) row { return row{text: a.tr(decisions[i].key)} }, now)
}

// ---- menu

type menuScreen struct{ list list }

var menuItems = []string{"name", "pinMode", "background", "offers", "withSaves", "verify", "language", "rescan", "addIP", "info", "debug", "quit"}

func (a *App) menu() []string {
	items := slices.Clone(menuItems)
	if !a.backend.CanBackground() {
		items = slices.DeleteFunc(items, func(s string) bool { return s == "background" })
	}
	if a.backend.HasBluetooth() {
		items = slices.Insert(items, slices.Index(items, "rescan"), "bluetooth")
	}
	if a.OpenFolder != nil && len(a.backend.Info().RomRoots) > 0 {
		items = slices.Insert(items, 0, "makeFolders")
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
	case "makeFolders":
		p := a.backend.Info()
		n, err := library.AddFolders(p.RomRoots[0], p.OS.SystemFolders)
		switch {
		case err != nil:
			a.push(&errorScreen{err.Error()})
		case n == 0:
			a.notify(a.tr("foldersAll"))
		default:
			a.notify(fmt.Sprintf("%s: %d", a.tr("foldersMade"), n))
		}
	case "name":
		a.push(newEditor(a.tr("name"), nameAlphabet, a.backend.Name(), func(v string) {
			a.save(func(c *config.Config) { c.DeviceName = v })
		}))
	case "pinMode":
		a.save(func(c *config.Config) { c.RequirePin = !c.RequirePin })
	case "background":
		a.save(func(c *config.Config) { c.Background = !c.Background })
		if a.backend.Config().Background {
			a.notify(a.tr("backgroundOn"))
		}
	case "offers":
		a.save(func(c *config.Config) {
			next := map[string]string{"ask": "always", "always": "never", "never": "ask"}[c.AcceptOffers]
			if next == "" {
				next = "always"
			}
			c.AcceptOffers = next
		})
	case "withSaves":
		a.save(func(c *config.Config) { c.SavesWithGames = !c.SavesWithGames })
		if a.backend.Config().SavesWithGames {
			a.notify(a.tr("withSavesOn"))
		}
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
		case "background":
			r.right = onOff(cfg.Background)
		case "offers":
			r.right = a.tr("offers_" + cfg.AcceptOffers)
		case "withSaves":
			r.right = onOff(cfg.SavesWithGames)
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
