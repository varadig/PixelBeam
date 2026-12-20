package detect

import (
	"io"
	"testing"
	"time"
)

func TestMapButtons(t *testing.T) {
	pad := InputDevice{Name: "pad", Abs: []AbsAxis{{Code: 0, Min: -32767, Max: 32767}, {Code: 17, Min: -1, Max: 1}}}
	events := make(chan event)
	go func() {
		for _, e := range []event{
			{pad, evAbs, 0, 900},
			{pad, evAbs, 17, -1},
			{pad, evAbs, 17, 0},
			{pad, evAbs, 0, -32000},
			{pad, evKey, 304, 0},
			{pad, evKey, 304, 1},
		} {
			time.Sleep(30 * time.Millisecond)
			events <- e
		}
	}()
	got := mapButtons(io.Discard, events, 80*time.Millisecond, 5*time.Millisecond)
	want := map[string]Binding{
		"up":   {"pad", "EV_ABS", 17, -1},
		"down": {"pad", "EV_ABS", 0, -1},
		"left": {"pad", "EV_KEY", 304, 1},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %+v, want %+v", k, got[k], v)
		}
	}
}
