package detect

import (
	"fmt"
	"io"
	"time"
)

const (
	evKey = 1
	evAbs = 3
)

var buttons = []string{"up", "down", "left", "right", "a", "b", "x", "y", "l", "r", "start", "select"}

type event struct {
	dev       InputDevice
	typ, code uint16
	value     int32
}

// Binding is what one physical button sends. Value is the direction for axes.
type Binding struct {
	Device string `json:"device"`
	Type   string `json:"type"`
	Code   int    `json:"code"`
	Value  int    `json:"value"`
}

// press reports whether the event is a button press, as opposed to a release or
// an axis resting around its centre.
func press(e event) (Binding, bool) {
	b := Binding{Device: e.dev.Name, Code: int(e.code), Value: 1}
	if e.typ == evKey {
		b.Type = "EV_KEY"
		return b, e.value == 1
	}
	for _, a := range e.dev.Abs {
		if a.Code != int(e.code) {
			continue
		}
		b.Type = "EV_ABS"
		off := int64(e.value) - (int64(a.Min)+int64(a.Max))/2
		if off < 0 {
			off, b.Value = -off, -1
		}
		return b, off > (int64(a.Max)-int64(a.Min))/4
	}
	return b, false
}

func mapButtons(w io.Writer, events <-chan event, perButton, quiet time.Duration) map[string]Binding {
	out := map[string]Binding{}
	for _, name := range buttons {
		settle(events, quiet)
		fmt.Fprintf(w, "Press %-6s (wait %s to skip): ", name, perButton)
		timeout := time.After(perButton)
	wait:
		for {
			select {
			case e := <-events:
				if b, ok := press(e); ok {
					out[name] = b
					fmt.Fprintf(w, "%s code=%d value=%d\n", b.Type, b.Code, b.Value)
					break wait
				}
			case <-timeout:
				fmt.Fprintln(w, "skipped")
				break wait
			}
		}
	}
	return out
}

// settle swallows the tail of the previous press, such as a stick still moving.
func settle(events <-chan event, quiet time.Duration) {
	timer := time.NewTimer(quiet)
	defer timer.Stop()
	for {
		select {
		case e := <-events:
			if _, ok := press(e); ok {
				timer.Reset(quiet)
			}
		case <-timer.C:
			return
		}
	}
}
