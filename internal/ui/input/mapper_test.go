package input

import (
	"testing"

	"pixelbeam/internal/detect"
)

func TestMapper(t *testing.T) {
	keys, err := Keymap("muos-h700", nil)
	if err != nil {
		t.Fatal(err)
	}
	m := newMapper(keys)
	axes := []detect.AbsAxis{{Code: 0, Min: -32767, Max: 32767}, {Code: 17, Min: -1, Max: 1}}
	check := func(what string, want ...Button) {
		t.Helper()
		var w Held
		for _, b := range want {
			w[b] = true
		}
		if got := m.held(); got != w {
			t.Errorf("%s: %v", what, got)
		}
	}

	m.event(0, evKey, 304, 1, axes)
	m.event(0, evKey, 304, 0, axes)
	check("short tap", A)
	check("after tap")
	m.event(0, evKey, 305, 1, axes)
	m.event(0, evKey, 305, 2, axes)
	check("held", B)
	check("still held", B)
	m.event(0, evKey, 305, 0, axes)
	m.event(0, evAbs, 17, -1, axes)
	check("hat up", Up)
	m.event(0, evAbs, 17, 0, axes)
	check("hat centred")
	m.event(0, evAbs, 0, 12000, axes)
	check("stick in dead zone")
	m.event(0, evAbs, 0, 30000, axes)
	check("stick right", Right)
	m.event(0, evAbs, 0, -30000, axes)
	check("stick left", Left)
}

func TestCustomKeymap(t *testing.T) {
	keys, err := Keymap("gamepi20", map[string]int{"A": 305, "b": 304})
	if err != nil || keys[305] != A || keys[304] != B {
		t.Fatal(keys, err)
	}
	for _, bad := range []map[string]int{{"fire": 1}, {"a": 0}} {
		if _, err := Keymap("gamepi20", bad); err == nil {
			t.Error("accepted", bad)
		}
	}
	if _, err := Keymap("nope", nil); err == nil {
		t.Error("unknown keymap accepted")
	}
}

func TestH700RawLayout(t *testing.T) {
	// The key sets of muOS 2601 and 2606 on the H700.
	old := []detect.InputDevice{{Keys: []int{304, 305, 306, 307, 308, 309, 310, 311, 312, 313, 314, 315, 316}}}
	new := []detect.InputDevice{{Keys: []int{114, 115, 304, 305, 307, 308, 310, 311, 312, 313, 314, 315, 316}}}
	if got := layoutFor("muos-h700", new); got != "muos-h700" {
		t.Fatal(got)
	}
	keys, err := Keymap(layoutFor("muos-h700", old), nil)
	if err != nil {
		t.Fatal(err)
	}
	for code, b := range map[uint16]Button{308: L, 309: R, 310: Select, 311: Start, 307: X, 306: Y} {
		if keys[code] != b {
			t.Fatalf("%d: %v", code, keys[code])
		}
	}
	if _, ok := keys[315]; ok {
		t.Fatal("R2 is mapped")
	}
}
