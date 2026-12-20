package ui

import (
	"fmt"
	"strings"
	"time"

	"pixelbeam/internal/server"
	"pixelbeam/internal/transfer"
	"pixelbeam/internal/ui/gfx"
)

const stripH = 20

// job is one line of the queue, in either direction.
type job struct {
	out         bool
	id          int // of a download, for retrying
	title       string
	state       transfer.State
	done, total int64
	speed       float64
	eta         time.Duration
	note        string
	dir         string // where a download goes

	peer, upload string // of an upload, for stopping
}

func (a *App) jobs() []job {
	var out []job
	for _, it := range a.backend.Items() {
		out = append(out, job{
			id: it.ID, title: it.Game.Title, state: it.State, done: it.Done, total: it.Total,
			speed: it.Speed, eta: it.ETA, dir: it.Dir, note: strings.TrimSpace(it.Err + " " + it.Warning + " " + a.saveNote(it.SaveNote)),
		})
	}
	for _, u := range a.backend.Uploads() {
		j := job{out: true, title: u.Title, done: u.Sent, total: u.Total, peer: u.Peer, upload: u.ID}
		switch u.State {
		case server.UploadWaiting:
			j.state = transfer.Waiting
		case server.UploadRunning:
			j.state = transfer.Running
		case server.UploadDone:
			j.state = transfer.Done
		case server.UploadStopped:
			j.state, j.note = transfer.Failed, a.tr("interrupted")
			if u.Canceled {
				j.state, j.note = transfer.Canceled, ""
			}
		}
		out = append(out, j)
	}
	return out
}

// current is the job worth showing, a running one before a waiting one, and how
// many more are pending.
func current(jobs []job) (found job, rest int, ok bool) {
	for _, j := range jobs {
		if j.state > transfer.Running {
			continue
		}
		if !ok {
			found, ok = j, true
			continue
		}
		rest++
		if j.state == transfer.Running && found.state != transfer.Running {
			found = j
		}
	}
	return found, rest, ok
}

// strip shows the running transfer on every screen.
func (a *App) strip(c gfx.Canvas, j job, rest int) {
	y := gfx.Height - footerH - stripH
	c.Fill(0, y, gfx.Width, stripH, gfx.Panel)
	c.Fill(0, y, gfx.Width, 3, gfx.Selection)
	c.Fill(0, y, int(gfx.Width*j.done/max(j.total, 1)), 3, gfx.Accent)

	icon := gfx.Download
	if j.out {
		icon = gfx.Upload
	}
	c.Icon(6, y+8, icon, gfx.Accent)
	right := a.tr("waiting")
	if j.state == transfer.Running {
		right = fmt.Sprintf("%d%%", j.done*100/max(j.total, 1))
		if j.speed > 0 {
			right += "  " + size(int64(j.speed)) + "/s"
		}
	}
	if rest > 0 {
		right += fmt.Sprintf("  +%d", rest)
	}
	w := c.TextWidth(right, gfx.Small)
	c.Text(gfx.Width-6-w, y+5, w+2, 0, right, gfx.Small, gfx.Foreground)
	c.Text(20, y+5, gfx.Width-34-w, 0, j.title, gfx.Small, gfx.Foreground)
}

// announce reports each transfer that has finished since the last look.
func (a *App) announce() {
	for _, j := range a.jobs() {
		key := fmt.Sprint(j.out, j.id, j.title, j.total)
		if j.state <= transfer.Running {
			delete(a.seen, key)
			continue
		}
		if a.seen[key] {
			continue
		}
		a.seen[key] = true
		switch {
		case j.state == transfer.Done && j.out:
			a.notify(a.tr("sent") + ": " + j.title)
		case j.state == transfer.Done:
			a.notify(a.tr("received") + ": " + j.title)
		case j.state == transfer.Failed:
			a.notify(a.tr("failed") + ": " + j.title)
		}
	}
}

func (a *App) saveNote(note string) string {
	switch note {
	case transfer.SavesCopying:
		return a.tr("savesCopying")
	case transfer.SavesCopied:
		return a.tr("savesCopied")
	case transfer.SavesKept:
		return a.tr("savesKept")
	}
	return note
}
