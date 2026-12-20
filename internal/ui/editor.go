package ui

import (
	"slices"
	"strings"
	"time"

	"pixelbeam/internal/ui/gfx"
	"pixelbeam/internal/ui/input"
)

// editor enters a short text with the d-pad.
type editor struct {
	title    string
	alphabet []rune
	value    []rune
	pos      int
	done     func(string)
	ends     []int // right edge of each drawn character, for the mouse
}

func (e *editor) click(x, y int) {
	if y < 98 || y >= 122 || x < 11 {
		return
	}
	for i, end := range e.ends {
		if x < end {
			e.pos = i
			return
		}
	}
}

func newEditor(title, alphabet, value string, done func(string)) *editor {
	e := &editor{title: title, alphabet: []rune(alphabet), value: []rune(value), done: done}
	if len(e.value) == 0 {
		e.value = []rune{e.alphabet[0]}
	}
	e.pos = len(e.value) - 1
	return e
}

const maxEdit = 24

func (e *editor) press(a *App, b input.Button) {
	switch b {
	case input.Up, input.Down:
		step := 1
		if b == input.Down {
			step = len(e.alphabet) - 1
		}
		i := max(0, slices.Index(e.alphabet, e.value[e.pos]))
		e.value[e.pos] = e.alphabet[(i+step)%len(e.alphabet)]
	case input.Left:
		e.pos = max(0, e.pos-1)
	case input.Right:
		if e.pos++; e.pos == len(e.value) {
			if len(e.value) < maxEdit {
				e.value = append(e.value, e.value[e.pos-1])
			} else {
				e.pos--
			}
		}
	case input.X:
		if len(e.value) > 1 {
			e.value = slices.Delete(e.value, e.pos, e.pos+1)
			e.pos = min(e.pos, len(e.value)-1)
		}
	case input.A:
		a.pop()
		e.done(strings.TrimSpace(string(e.value)))
	case input.B:
		a.pop()
	}
}

func (e *editor) draw(a *App, c gfx.Canvas, _ time.Time) bool {
	c.Text(12, 50, gfx.Width-24, 0, e.title, gfx.Bold, gfx.Foreground)
	x := 12
	e.ends = e.ends[:0]
	for i, r := range e.value {
		s := string(r)
		w := max(9, c.TextWidth(s, gfx.Bold)+1)
		if x+w > gfx.Width-12 {
			break
		}
		if i == e.pos {
			c.Fill(x-1, 98, w+2, 22, gfx.Selection)
			c.Fill(x-1, 120, w+2, 2, gfx.Accent)
		}
		c.Text(x, 101, w+4, 0, s, gfx.Bold, gfx.Foreground)
		x += w + 2
		e.ends = append(e.ends, x-1)
	}
	return false
}

func (e *editor) footer(a *App) string {
	return a.hints("hEdit", "hOK", "hBack", "hDelete")
}

func (e *editor) header(a *App) string { return "PixelBeam" }
