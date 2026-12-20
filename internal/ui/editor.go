package ui

import (
	"slices"
	"strings"
	"time"
	"unicode"

	"pixelbeam/internal/ui/gfx"
	"pixelbeam/internal/ui/input"
)

// editor enters a short text with the d-pad or a keyboard.
type editor struct {
	title    string
	alphabet []rune
	value    []rune
	pos      int
	done     func(string)
	ends     []int // right edge of each drawn character, for the mouse
	limit    int
	caret    bool // a keyboard is in use: pos is between characters
	fresh    bool // the first typed character replaces the value
}

func (e *editor) click(x, y int) {
	if y < 98 || y >= 122 || x < 11 {
		return
	}
	for i, end := range e.ends {
		if x < end {
			e.pos, e.fresh = i, false
			return
		}
	}
	if e.caret {
		e.pos, e.fresh = len(e.value), false
	}
}

func newEditor(title, alphabet, value string, done func(string)) *editor {
	e := &editor{title: title, alphabet: []rune(alphabet), value: []rune(value), done: done, limit: maxEdit, fresh: true}
	if e.digits() {
		e.limit = len(e.value)
	}
	if len(e.value) == 0 {
		e.value = []rune{e.alphabet[0]}
	}
	e.pos = len(e.value) - 1
	return e
}

const maxEdit = 24

func (e *editor) digits() bool {
	return !slices.ContainsFunc(e.alphabet, func(r rune) bool { return !unicode.IsDigit(r) })
}

// keyboard switches to caret editing, with the caret at the end.
func (e *editor) keyboard() {
	if !e.caret {
		e.caret, e.pos = true, len(e.value)
	}
}

// gamepad returns to editing the character under the cursor.
func (e *editor) gamepad() {
	e.fresh = false
	if !e.caret {
		return
	}
	e.caret = false
	if len(e.value) == 0 {
		e.value = []rune{e.alphabet[0]}
	}
	e.pos = min(e.pos, len(e.value)-1)
}

func (e *editor) typed(_ *App, r rune) {
	if !unicode.IsPrint(r) || (e.digits() && !slices.Contains(e.alphabet, r)) {
		return
	}
	e.keyboard()
	if e.fresh {
		e.value, e.pos, e.fresh = e.value[:0], 0, false
	}
	if len(e.value) < e.limit {
		e.value = slices.Insert(e.value, e.pos, r)
		e.pos++
	}
}

func (e *editor) edit(a *App, k Key) {
	e.keyboard()
	all := e.fresh
	e.fresh = false
	switch k {
	case KeyLeft:
		e.pos = max(0, e.pos-1)
	case KeyRight:
		e.pos = min(len(e.value), e.pos+1)
	case KeyHome:
		e.pos = 0
	case KeyEnd:
		e.pos = len(e.value)
	case KeyBackspace, KeyDelete:
		switch {
		case all:
			e.value, e.pos = e.value[:0], 0
		case k == KeyBackspace && e.pos > 0:
			e.pos--
			e.value = slices.Delete(e.value, e.pos, e.pos+1)
		case k == KeyDelete && e.pos < len(e.value):
			e.value = slices.Delete(e.value, e.pos, e.pos+1)
		}
	case KeyEnter:
		e.accept(a)
	case KeyEscape:
		a.pop()
	}
}

func (e *editor) accept(a *App) {
	a.pop()
	e.done(strings.TrimSpace(string(e.value)))
}

func (e *editor) press(a *App, b input.Button) {
	if b != input.A && b != input.B && b != input.Start {
		e.gamepad()
	}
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
			if len(e.value) < e.limit {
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
	case input.A, input.Start:
		e.accept(a)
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
		if a.Keyboard && e.fresh {
			c.Fill(x-1, 98, w+2, 22, gfx.Selection)
		} else if i == e.pos && !e.caret {
			c.Fill(x-1, 98, w+2, 22, gfx.Selection)
			c.Fill(x-1, 120, w+2, 2, gfx.Accent)
		}
		c.Text(x, 101, w+4, 0, s, gfx.Bold, gfx.Foreground)
		x += w + 2
		e.ends = append(e.ends, x-1)
	}
	if e.caret && !e.fresh {
		at := 12
		if e.pos > 0 && len(e.ends) > 0 {
			at = e.ends[min(e.pos, len(e.ends))-1]
		}
		c.Fill(at-1, 98, 2, 22, gfx.Accent)
	}
	return false
}

func (e *editor) footer(a *App) string {
	if a.Keyboard {
		return a.hints("hEnter", "hEsc")
	}
	return a.hints("hEdit", "hOK", "hBack", "hDelete")
}

func (e *editor) header(a *App) string { return "PixelBeam" }
