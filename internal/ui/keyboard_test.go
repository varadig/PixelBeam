package ui

import (
	"testing"

	"pixelbeam/internal/ui/input"
)

func typeAll(a *App, s string) {
	for _, r := range s {
		a.Type(r)
	}
}

func TestTypeText(t *testing.T) {
	var got string
	a := &App{}
	open := func(alphabet, value string) {
		a.stack = []screen{&peersScreen{}, newEditor("", alphabet, value, func(v string) { got = v })}
	}
	open(nameAlphabet, "Old name")
	typeAll(a, "Gábor PX")
	a.Key(KeyBackspace)
	a.Key(KeyHome)
	a.Key(KeyDelete)
	typeAll(a, "g")
	a.Key(KeyEnter)
	if got != "gábor P" || a.Typing() {
		t.Errorf("name = %q", got)
	}

	open(nameAlphabet, "abc")
	a.Key(KeyBackspace)
	a.Press(input.Up)
	a.Press(input.A)
	if got != "B" {
		t.Errorf("gamepad after keyboard = %q", got)
	}

	open("0123456789", "0000")
	typeAll(a, "1x2345")
	a.Key(KeyEnter)
	if got != "1234" {
		t.Errorf("PIN = %q", got)
	}
}

func TestTypeIP(t *testing.T) {
	var got string
	a := &App{}
	for _, typed := range []string{"192.168.1.12", "10.0.0.5", "192,168 1.12"} {
		a.stack = []screen{&peersScreen{}, newIPEditor("", func(v string) { got = v })}
		typeAll(a, typed)
		a.Key(KeyEnter)
		want := typed
		if typed == "192,168 1.12" {
			want = "192.168.1.12"
		}
		if got != want {
			t.Errorf("typed %q, got %q", typed, got)
		}
	}
}
