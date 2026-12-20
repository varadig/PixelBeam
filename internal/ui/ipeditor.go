package ui

import (
	"strconv"
	"strings"
	"time"

	"pixelbeam/internal/ui/gfx"
	"pixelbeam/internal/ui/input"
)

// ipEditor enters an IPv4 address: four number fields and an on-screen keypad.
type ipEditor struct {
	fields [4]string
	field  int
	fresh  bool // the next digit replaces the field
	key    int  // selected key of the keypad
	done   func(string)
	passed bool // the last digit moved on by itself
}

// The wide OK key is last, below the grid of three columns.
var ipKeys = []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", ".", "0", "←", "OK"}

const (
	ipColumns = 3
	ipOK      = 12

	fieldX, fieldY, fieldW, fieldH, fieldStep = 39, 46, 50, 22, 64
	keyX, keyY, keyW, keyH, keyStepX, keyStep = 66, 76, 60, 21, 64, 23
)

// newIPEditor starts in the first empty field of value, else in the last one.
func newIPEditor(value string, done func(string)) *ipEditor {
	e := &ipEditor{done: done, fresh: true}
	copy(e.fields[:], strings.Split(value, "."))
	for e.field < 3 && e.fields[e.field] != "" {
		e.field++
	}
	return e
}

func (e *ipEditor) move(field int) {
	e.field, e.fresh, e.passed = max(0, min(3, field)), true, false
}

func (e *ipEditor) digit(d string) {
	v := e.fields[e.field]
	if e.fresh || v == "0" {
		v = ""
	}
	n, _ := strconv.Atoi(v + d)
	if len(v) >= 3 || n > 255 {
		return
	}
	e.fields[e.field], e.fresh = strconv.Itoa(n), false
	// No further digit fits: go on by itself.
	if n*10 > 255 && e.field < 3 {
		e.move(e.field + 1)
		e.passed = true
	}
}

func (e *ipEditor) typed(_ *App, r rune) {
	switch {
	case r >= '0' && r <= '9':
		e.passed = false
		e.digit(string(r))
	case r == '.' || r == ',' || r == ' ':
		// A dot typed after a full field must not skip the next one.
		if e.passed {
			e.passed = false
		} else {
			e.move(e.field + 1)
		}
	}
}

func (e *ipEditor) edit(a *App, k Key) {
	switch k {
	case KeyLeft:
		e.move(e.field - 1)
	case KeyRight, KeyTab:
		e.move(e.field + 1)
	case KeyHome:
		e.move(0)
	case KeyEnd:
		e.move(3)
	case KeyBackspace:
		e.passed = false
		e.erase()
	case KeyDelete:
		e.fields[e.field], e.passed = "", false
	case KeyEnter:
		e.accept(a)
	case KeyEscape:
		a.pop()
	}
}

func (e *ipEditor) erase() {
	v := e.fields[e.field]
	if v == "" {
		e.move(e.field - 1)
		v = e.fields[e.field]
	}
	if v != "" {
		e.fields[e.field] = v[:len(v)-1]
	}
	e.fresh = false
}

// accept jumps to the first empty field instead of taking a partial address.
func (e *ipEditor) accept(a *App) {
	for i, v := range e.fields {
		if v == "" {
			e.move(i)
			return
		}
	}
	a.pop()
	e.done(strings.Join(e.fields[:], "."))
}

func (e *ipEditor) enter(a *App) {
	switch k := ipKeys[e.key]; k {
	case "OK":
		e.accept(a)
	case "←":
		e.erase()
	case ".":
		e.move(e.field + 1)
	default:
		e.digit(k)
	}
}

func (e *ipEditor) press(a *App, b input.Button) {
	switch b {
	case input.Left, input.Right:
		if e.key == ipOK {
			return
		}
		step := 1
		if b == input.Left {
			step = ipColumns - 1
		}
		e.key = e.key/ipColumns*ipColumns + (e.key%ipColumns+step)%ipColumns
	case input.Up:
		switch {
		case e.key == ipOK:
			e.key = ipOK - 2
		case e.key < ipColumns:
			e.key = ipOK
		default:
			e.key -= ipColumns
		}
	case input.Down:
		switch {
		case e.key == ipOK:
			e.key = 1
		case e.key+ipColumns >= ipOK:
			e.key = ipOK
		default:
			e.key += ipColumns
		}
	case input.L:
		e.move(e.field - 1)
	case input.R:
		e.move(e.field + 1)
	case input.A:
		e.enter(a)
	case input.X:
		e.erase()
	case input.Start:
		e.accept(a)
	case input.B:
		a.pop()
	}
}

func keyRect(i int) (x, y, w int) {
	if i == ipOK {
		return keyX, keyY + 4*keyStep, 2*keyStepX + keyW
	}
	return keyX + i%ipColumns*keyStepX, keyY + i/ipColumns*keyStep, keyW
}

func (e *ipEditor) click(a *App, x, y int) {
	for i := range e.fields {
		left := fieldX + i*fieldStep
		if x >= left && x < left+fieldW && y >= fieldY && y < fieldY+fieldH {
			e.move(i)
			return
		}
	}
	for i := range ipKeys {
		left, top, w := keyRect(i)
		if x >= left && x < left+w && y >= top && y < top+keyH {
			e.key = i
			e.enter(a)
			return
		}
	}
}

func (e *ipEditor) draw(a *App, c gfx.Canvas, _ time.Time) bool {
	center := func(x, y, w int, s string) {
		c.Text(x+(w-c.TextWidth(s, gfx.Bold))/2, y+3, w, 0, s, gfx.Bold, gfx.Foreground)
	}
	c.Text(12, 25, gfx.Width-24, 0, a.tr("ipTitle"), gfx.Bold, gfx.Foreground)
	for i, v := range e.fields {
		x := fieldX + i*fieldStep
		if i == e.field {
			c.Fill(x, fieldY, fieldW, fieldH, gfx.Selection)
			c.Fill(x, fieldY+fieldH, fieldW, 2, gfx.Accent)
		} else {
			c.Fill(x, fieldY, fieldW, fieldH, gfx.Panel)
		}
		center(x, fieldY, fieldW, v)
		if i < 3 {
			center(x+fieldW, fieldY, fieldStep-fieldW, ".")
		}
	}
	for i, k := range ipKeys {
		x, y, w := keyRect(i)
		if i == e.key {
			c.Fill(x, y, w, keyH, gfx.Selection)
			c.Fill(x, y+keyH-2, w, 2, gfx.Accent)
		} else {
			c.Fill(x, y, w, keyH, gfx.Panel)
		}
		center(x, y, w, k)
	}
	return false
}

func (e *ipEditor) footer(a *App) string {
	if a.Keyboard {
		return a.hints("hEnter", "hEsc")
	}
	return a.hints("hSelect", "hField", "hDelete", "hBack")
}

func (e *ipEditor) header(a *App) string { return "PixelBeam" }
