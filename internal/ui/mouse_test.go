package ui

import (
	"context"
	"testing"
	"time"

	"pixelbeam/internal/ui/gfx"
	"pixelbeam/internal/ui/input"
)

func TestListAt(t *testing.T) {
	l := list{sel: 7}
	l.draw(gfx.New(), bodyTop, 3*rowH, 10, func(int) row { return row{} }, time.Time{})
	if i, ok := l.at(bodyTop + rowH + 1); !ok || i != l.top+1 {
		t.Errorf("second row: %d %v, top %d", i, ok, l.top)
	}
	for _, y := range []int{bodyTop - 1, bodyTop + 3*rowH} {
		if _, ok := l.at(y); ok {
			t.Errorf("hit outside the list at %d", y)
		}
	}
}

func TestClickEditor(t *testing.T) {
	a := New(context.Background(), nil)
	e := newEditor("t", "0123456789", "123", func(string) {})
	e.draw(a, gfx.New(), time.Time{})
	a.push(e)
	a.body = bodyH
	a.Click(13, 105)
	if e.pos != 0 {
		t.Errorf("pos %d", e.pos)
	}
	a.hits = []hit{{0, 50, input.B}}
	a.Click(10, gfx.Height-1)
	if a.top() == screen(e) {
		t.Error("footer click did not go back")
	}
}
