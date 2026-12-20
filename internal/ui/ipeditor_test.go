package ui

import (
	"testing"

	"pixelbeam/internal/ui/input"
)

func TestIPEditor(t *testing.T) {
	var got string
	a := &App{}
	e := newIPEditor("192.168.68.", func(v string) { got = v })
	a.stack = []screen{&peersScreen{}, e}
	if e.field != 3 {
		t.Fatalf("starts in field %d", e.field)
	}
	// Retype: a selected field is replaced, a full one passes on.
	e.move(2)
	e.digit("1")
	e.press(a, input.R)
	e.press(a, input.Start)
	if got != "" || e.field != 3 {
		t.Fatalf("partial address taken: %q, field %d", got, e.field)
	}
	for _, d := range []string{"0", "1", "2"} {
		e.digit(d)
	}
	e.press(a, input.Start)
	if got != "192.168.1.12" || len(a.stack) != 1 {
		t.Fatalf("got %q", got)
	}

	e = newIPEditor("", func(string) {})
	for _, d := range []string{"2", "5", "6", "0", "7"} {
		e.digit(d)
	}
	// 256 does not fit, so the 6 is dropped and 250 passes on to the next field.
	if e.fields != [4]string{"250", "7", "", ""} {
		t.Errorf("fields = %q", e.fields)
	}
	e.erase()
	e.erase()
	if e.field != 0 || e.fields[0] != "25" {
		t.Errorf("after erase: field %d, %q", e.field, e.fields)
	}
}

func TestIPKeypad(t *testing.T) {
	a := &App{}
	e := newIPEditor("", func(string) {})
	for i := range ipKeys {
		x, y, w := keyRect(i)
		if y+keyH > bodyTop+bodyH-stripH {
			t.Errorf("key %d hidden by the transfer strip", i)
		}
		if ipKeys[i] == "5" {
			e.click(a, x+w/2, y+keyH/2)
		}
	}
	e.press(a, input.Up)
	e.press(a, input.A)
	if e.fields[0] != "52" {
		t.Errorf("fields = %q", e.fields)
	}
}
