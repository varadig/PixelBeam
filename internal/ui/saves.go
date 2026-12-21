package ui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"pixelbeam/internal/core"
	"pixelbeam/internal/discovery"
	"pixelbeam/internal/library"
	"pixelbeam/internal/saves"
	"pixelbeam/internal/server"
	"pixelbeam/internal/systems"
	"pixelbeam/internal/transfer"
	"pixelbeam/internal/ui/gfx"
	"pixelbeam/internal/ui/input"
)

// savesScreen lists the saves to send, or those of the peer to download. A
// server's are listed by device first.
type savesScreen struct {
	list    list
	peer    discovery.Peer
	src     transfer.Source
	send    bool
	loading bool
	sets    []saves.Set
	devices []string // non-nil: the rows are these, not saves
	marked  marks    // nil: not marking; by row
	cancel  context.CancelFunc
}

func saveSize(s saves.Set) (n int64) {
	for _, f := range s.Files {
		n += f.Size
	}
	return n
}

func (s *savesScreen) load(a *App) {
	s.loading = true
	src, send := s.src, s.send
	// A server keeps the saves of any game.
	server := s.peer.Device == "server"
	ctx, cancel := context.WithCancel(a.ctx)
	s.cancel = cancel
	a.run(func() func() {
		defer cancel()
		var sets []saves.Set
		var err error
		if send {
			sets = a.backend.LocalSaves()
			var games []library.Game
			if !server {
				if games, err = a.backend.RemoteGames(ctx, src); err == nil {
					sets = usable(sets, games)
				}
			}
		} else if sets, err = a.backend.RemoteSaves(ctx, src); err == nil {
			sets = usable(sets, a.backend.Local())
		}
		return func() { s.loaded(a, sets, err) }
	})
}

// usable drops the saves of games the receiving side does not have.
func usable(sets []saves.Set, games []library.Game) []saves.Set {
	have := map[string]bool{}
	for _, g := range games {
		have[g.System+"|"+strings.ToLower(saves.Name(g))] = true
	}
	return slices.DeleteFunc(sets, func(x saves.Set) bool { return !have[x.System+"|"+strings.ToLower(x.Name)] })
}

func (s *savesScreen) loaded(a *App, sets []saves.Set, err error) {
	at := slices.Index(a.stack, screen(s))
	if at < 0 {
		return
	}
	s.loading = false
	switch {
	case errors.Is(err, core.ErrPIN):
		a.stack = a.stack[:at+1]
		s.askPIN(a, func() { s.load(a) })
	case err != nil:
		a.stack = append(a.stack[:at], &errorScreen{err.Error()})
	default:
		slices.SortStableFunc(sets, func(x, y saves.Set) int {
			return strings.Compare(library.SortKey(x.Name), library.SortKey(y.Name))
		})
		s.sets = sets
		for _, x := range sets {
			if x.Device != "" && !slices.Contains(s.devices, x.Device) {
				s.devices = append(s.devices, x.Device)
			}
		}
		slices.Sort(s.devices)
	}
}

func (s *savesScreen) askPIN(a *App, then func()) {
	if s.src.PIN != "" {
		a.notify(a.tr("wrongPin"))
	}
	a.push(newEditor(a.tr("pinTitle"), "0123456789", "0000", func(pin string) {
		s.src.PIN = pin
		then()
	}))
}

func (s *savesScreen) rows() int {
	if s.devices != nil {
		return len(s.devices)
	}
	return len(s.sets)
}

// of returns the saves a server keeps of a device.
func (s *savesScreen) of(device string) []saves.Set {
	return slices.DeleteFunc(slices.Clone(s.sets), func(x saves.Set) bool { return x.Device != device })
}

func (s *savesScreen) canHold() bool {
	return s.marked == nil && !s.loading && s.devices == nil && s.list.sel < len(s.sets)
}

func (s *savesScreen) hold(a *App) { s.marked = marks{strconv.Itoa(s.list.sel): true} }

// toggle marks or unmarks a row; only one version of a game can be marked.
func (s *savesScreen) toggle(i int) {
	key := strconv.Itoa(i)
	if s.marked[key] {
		delete(s.marked, key)
		return
	}
	for j, x := range s.sets {
		if x.System == s.sets[i].System && x.Name == s.sets[i].Name {
			delete(s.marked, strconv.Itoa(j))
		}
	}
	s.marked[key] = true
}

// markAll marks the current saves, or clears if they are marked already.
func (s *savesScreen) markAll() {
	var missing []int
	for i, x := range s.sets {
		if x.Version == "" && !s.marked[strconv.Itoa(i)] {
			missing = append(missing, i)
		}
	}
	if len(missing) == 0 {
		clear(s.marked)
	}
	for _, i := range missing {
		s.toggle(i)
	}
}

func (s *savesScreen) header(a *App) string {
	if s.marked != nil {
		return fmt.Sprintf("%s: %d", a.tr("marked"), len(s.marked))
	}
	key := "getSaves"
	if s.send {
		key = "sendSaves"
	}
	return a.tr(key) + ": " + s.peer.Name
}

func (s *savesScreen) footer(a *App) string {
	switch {
	case s.loading:
		return a.hints("hCancel")
	case s.marked != nil && s.send:
		return a.hints("hMark", "hSendMarked", "hAll", "hCancel")
	case s.marked != nil:
		return a.hints("hMark", "hDownload", "hAll", "hCancel")
	case s.devices != nil:
		return a.hints("hSelect", "hBack", "hQueue")
	}
	return a.hints("hSelect", "hHold", "hBack", "hQueue")
}

func (s *savesScreen) press(a *App, b input.Button) {
	s.list.press(b, s.rows(), pageRows, a.now)
	row := s.list.sel < s.rows()
	switch {
	case s.marked != nil:
		s.pressMarking(a, b, row)
	case b == input.B:
		if s.loading {
			s.cancel()
		}
		a.pop()
	case b != input.A || !row:
	case s.devices != nil:
		child := *s
		child.sets, child.devices, child.list = s.of(s.devices[s.list.sel]), nil, list{moved: a.now}
		a.push(&child)
	default:
		a.push(&saveConfirm{from: s, sets: []saves.Set{s.sets[s.list.sel]}, asked: a.now})
	}
}

func (s *savesScreen) pressMarking(a *App, b input.Button, row bool) {
	switch b {
	case input.B:
		s.marked = nil
	case input.A:
		if row {
			s.toggle(s.list.sel)
		}
	case input.Select:
		s.markAll()
	case input.Y:
		var sets []saves.Set
		for i, x := range s.sets {
			if s.marked[strconv.Itoa(i)] {
				sets = append(sets, x)
			}
		}
		if len(sets) == 0 {
			a.notify(a.tr("noneMarked"))
			return
		}
		s.marked = nil
		a.push(&saveConfirm{from: s, sets: sets, asked: a.now})
	}
}

// transfer copies what pick returns; it runs off the UI thread.
func (s *savesScreen) transfer(a *App, pick func() []saves.Set) {
	peer, src := s.peer, s.src
	a.task(a.tr("saving"), func(ctx context.Context) func() {
		var res server.SaveResult
		var err error
		sets := pick()
		switch {
		case len(sets) == 0:
			return func() { a.notify(a.tr("noSaves")) }
		case s.send:
			res, err = a.backend.SendSaves(ctx, peer, src.PIN, sets)
		default:
			res, err = a.backend.FetchSaves(ctx, src, sets)
		}
		return func() {
			switch {
			case errors.Is(err, server.ErrDeclined):
				a.notify(a.tr("declined"))
			case errors.Is(err, core.ErrPIN):
				s.askPIN(a, func() { s.transfer(a, pick) })
			case err != nil:
				a.push(&errorScreen{err.Error()})
			case len(res.Failed) > 0:
				a.push(&errorScreen{fmt.Sprintf("%s (%d): %s", a.tr("saveFailed"), len(res.Failed), res.Failed[0])})
			case res.Written == 0:
				a.notify(a.tr("saveSame"))
			default:
				a.notify(fmt.Sprintf("%s: %d", a.tr("saveDone"), res.Written))
			}
		}
	}, nil)
}

func saveBar(c gfx.Canvas, y int, st core.SaveStatus) {
	c.Fill(12, y, gfx.Width-24, 6, gfx.Selection)
	c.Fill(12, y, int((gfx.Width-24)*st.Done/max(st.Total, 1)), 6, gfx.Accent)
	line := size(st.Done) + " / " + size(st.Total)
	if st.Speed > 0 {
		line += "  " + size(st.Speed) + "/s"
	}
	c.Text(12, y+10, gfx.Width-24, 0, line, gfx.Small, gfx.Foreground)
	c.Text(12, y+25, gfx.Width-24, 0, st.Name, gfx.Small, gfx.Muted)
}

// saveStrip shows the copying above the footer on every other screen.
func (a *App) saveStrip(c gfx.Canvas, st core.SaveStatus) {
	y := gfx.Height - footerH - stripH
	c.Fill(0, y, gfx.Width, stripH, gfx.Panel)
	c.Fill(0, y, int(gfx.Width*st.Done/max(st.Total, 1)), 2, gfx.Accent)
	right := fmt.Sprintf("%d%%", st.Done*100/max(st.Total, 1))
	if st.Speed > 0 {
		right += "  " + size(st.Speed) + "/s"
	}
	w := c.TextWidth(right, gfx.Small)
	c.Text(gfx.Width-6-w, y+4, w+2, 0, right, gfx.Small, gfx.Foreground)
	name := st.Name
	if name == "" {
		name = a.tr("saving")
	}
	c.Text(6, y+4, gfx.Width-20-w, 0, name, gfx.Small, gfx.Foreground)
}

// announceSaves tells the receiver how the saves sent to it have arrived.
func (a *App) announceSaves() {
	st := a.backend.SaveStatus()
	if st.Offered == a.offered {
		return
	}
	a.offered = st.Offered
	switch res := st.Last; {
	case len(res.Failed) > 0:
		a.push(&errorScreen{fmt.Sprintf("%s (%d): %s", a.tr("saveFailed"), len(res.Failed), res.Failed[0])})
	case res.Written == 0:
		a.notify(a.tr("saveSame"))
	default:
		a.notify(fmt.Sprintf("%s: %d", a.tr("saveArrived"), res.Written))
	}
}

// kinds tells what a set holds and when it was last written.
func (a *App) kinds(x saves.Set) string {
	var out []string
	if slices.ContainsFunc(x.Files, func(f saves.File) bool { return !f.State() }) {
		out = append(out, a.tr("saveFile"))
	}
	if slices.ContainsFunc(x.Files, saves.File.State) {
		out = append(out, a.tr("saveState"))
	}
	return strings.Join(out, "+") + " " + time.Unix(x.MTime(), 0).Format("01-02 15:04")
}

func (s *savesScreen) draw(a *App, c gfx.Canvas, now time.Time) bool {
	if s.loading || len(s.sets) == 0 {
		key := "noSaves"
		if s.loading {
			key = "loading"
		}
		c.Text(12, 50, gfx.Width-24, 0, a.tr(key), gfx.Regular, gfx.Muted)
		return false
	}
	return s.list.draw(c, bodyTop, a.body, s.rows(), func(i int) row {
		if s.devices != nil {
			d := s.devices[i]
			n := len(slices.DeleteFunc(s.of(d), func(x saves.Set) bool { return x.Version != "" }))
			return row{icon: gfx.Device, iconColor: gfx.Accent, text: saves.Label(d), right: fmt.Sprint(n)}
		}
		x := s.sets[i]
		r := row{text: x.Name, right: a.kinds(x)}
		if x.Version != "" {
			r.text, r.iconColor = a.tr("saveOld")+": "+x.Name, gfx.Muted
		}
		if s.marked != nil {
			r.icon, r.iconColor = box(s.marked[strconv.Itoa(i)])
		}
		return r
	}, now)
}

type saveConfirm struct {
	list  list
	from  *savesScreen
	sets  []saves.Set
	asked time.Time
}

func (s *saveConfirm) header(a *App) string { return s.from.header(a) }

func (s *saveConfirm) footer(a *App) string { return a.hints("hSelect", "hBack") }

func (s *saveConfirm) press(a *App, b input.Button) {
	s.list.press(b, 2, 2, a.now)
	switch b {
	case input.B:
		a.pop()
	case input.A:
		a.pop()
		if s.list.sel == 0 {
			s.from.transfer(a, func() []saves.Set { return s.sets })
		}
	}
}

func (s *saveConfirm) draw(a *App, c gfx.Canvas, now time.Time) bool {
	x := s.sets[0]
	title, info := x.Name, ""
	sys, _ := systems.Get(x.System)
	if len(s.sets) > 1 {
		title, info = fmt.Sprintf("%s: %d", a.tr("marked"), len(s.sets)), sys.Name+", …"
	} else {
		info = sys.Name + " · " + a.kinds(x)
	}
	c.Text(12, 28, gfx.Width-24, 0, title, gfx.Bold, gfx.Foreground)
	c.Text(12, 48, gfx.Width-24, 0, info, gfx.Small, gfx.Muted)
	scrolls := s.list.draw(c, 70, 2*rowH, 2, func(i int) row {
		return row{text: a.tr([]string{"saveGo", "saveNo"}[i])}
	}, now)
	paragraph(c, 12, 122, gfx.Width-24, a.tr("saveWarn"), gfx.Small)
	return scrolls
}
