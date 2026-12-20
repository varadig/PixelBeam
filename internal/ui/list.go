package ui

import (
	"image/color"
	"math"
	"time"

	"pixelbeam/internal/ui/gfx"
	"pixelbeam/internal/ui/input"
)

const (
	headerH = 20
	footerH = 18
	rowH    = 19
	bodyTop = headerH + 2
	bodyH   = gfx.Height - headerH - footerH - 4
)

type row struct {
	icon      gfx.Icon
	iconColor color.RGBA
	text      string
	right     string
}

type list struct {
	sel, top int
	moved    time.Time // the selected title starts scrolling after this

	y, shown, n int // as last drawn, for the mouse
}

// at returns the row drawn at that height.
func (l *list) at(y int) (int, bool) {
	if y < l.y {
		return 0, false
	}
	i := (y - l.y) / rowH
	return l.top + i, i < l.shown && l.top+i < l.n
}

func (l *list) press(b input.Button, n, page int, now time.Time) {
	old := l.sel
	switch b {
	case input.Up:
		l.sel = (l.sel - 1 + n) % max(n, 1)
	case input.Down:
		l.sel = (l.sel + 1) % max(n, 1)
	case input.L:
		l.sel -= page
	case input.R:
		l.sel += page
	}
	l.sel = max(0, min(l.sel, n-1))
	if l.sel != old {
		l.moved = now
	}
}

// draw renders the rows in the area and reports whether the selected one scrolls.
func (l *list) draw(c gfx.Canvas, y, height, n int, at func(int) row, now time.Time) bool {
	visible := height / rowH
	l.sel = max(0, min(l.sel, n-1))
	l.top = max(0, min(l.top, n-visible))
	if l.sel < l.top {
		l.top = l.sel
	}
	if l.sel >= l.top+visible {
		l.top = l.sel - visible + 1
	}
	l.y, l.shown, l.n = y, visible, n
	scrolling := false
	for i := l.top; i < n && i < l.top+visible; i++ {
		r := at(i)
		ry := y + (i-l.top)*rowH
		if i == l.sel {
			c.Fill(2, ry, gfx.Width-8, rowH, gfx.Selection)
			c.Fill(2, ry, 3, rowH, gfx.Accent)
		}
		x := 9
		if r.icon != gfx.NoIcon {
			c.Icon(x, ry+5, r.icon, r.iconColor)
		}
		x += gfx.IconSize + 5
		right := 0
		if r.right != "" {
			right = c.TextWidth(r.right, gfx.Small) + 6
			c.Text(gfx.Width-10-right+6, ry+3, right, 0, r.right, gfx.Small, gfx.Muted)
		}
		width := gfx.Width - 10 - x - right
		offset := 0
		if over := c.TextWidth(r.text, gfx.Regular) - width; over > 0 && i == l.sel {
			scrolling = true
			offset = marquee(now.Sub(l.moved), over)
		}
		c.Text(x, ry+2, width, offset, r.text, gfx.Regular, gfx.Foreground)
	}
	if n > visible {
		h := max(8, height*visible/n)
		c.Fill(gfx.Width-4, y+(height-h)*l.top/(n-visible), 2, h, gfx.Muted)
	}
	return scrolling
}

// marquee pauses at both ends of the text.
func marquee(t time.Duration, over int) int {
	const pause, speed = 1.0, 40.0
	run := float64(over) / speed
	// Not a loop: t is centuries if the selection has never moved.
	s := math.Mod(t.Seconds(), run+2*pause)
	return int(max(0, min(s-pause, run)) * speed)
}
