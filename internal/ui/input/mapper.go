package input

import (
	"fmt"
	"slices"
	"strings"

	"pixelbeam/internal/detect"
)

const (
	evKey = 1
	evAbs = 3
)

var names = [Count]string{"up", "down", "left", "right", "a", "b", "x", "y", "l", "r", "start", "select"}

// Measured on both handhelds with "probe --map"; see testdata/facts/keymap-*.
var gamepad = map[uint16]Button{
	304: A, 305: B, 308: X, 307: Y, 310: L, 311: R, 315: Start, 314: Select,
	544: Up, 545: Down, 546: Left, 547: Right,
}

// The H700 handhelds have X and Y the other way round, going by their labels.
// Measured on an RG35XX Plus with muOS 2606.
var h700 = map[uint16]Button{
	304: A, 305: B, 307: X, 308: Y, 310: L, 311: R, 315: Start, 314: Select,
	544: Up, 545: Down, 546: Left, 547: Right,
}

// muOS 2601 passes the H700 kernel codes through; later versions translate them.
// Measured on an RG35XX H, https://github.com/varadig/PixelBeam/issues/1
var h700Raw = map[uint16]Button{
	304: A, 305: B, 307: X, 306: Y, 308: L, 309: R, 311: Start, 310: Select,
	544: Up, 545: Down, 546: Left, 547: Right,
}

// layoutFor corrects the profile's layout by what the devices report: only the
// untranslated H700 pad has both BTN_C and BTN_Z.
func layoutFor(name string, devices []detect.InputDevice) string {
	for _, d := range devices {
		if name == "muos-h700" && slices.Contains(d.Keys, 306) && slices.Contains(d.Keys, 309) {
			return "muos-h700-raw"
		}
	}
	return name
}

var keyboard = map[uint16]Button{
	103: Up, 108: Down, 105: Left, 106: Right,
	44: A, 45: B, 30: Y, 31: X, 16: L, 17: R, 28: Start, 42: Select, 54: Select,
}

// Keymap returns the built-in layout of that name, with the buttons named in
// custom moved to the given key codes.
func Keymap(name string, custom map[string]int) (map[uint16]Button, error) {
	out := map[uint16]Button{}
	add := func(m map[uint16]Button) {
		for code, b := range m {
			out[code] = b
		}
	}
	switch name {
	case "gamepi20":
		add(gamepad)
	case "muos-h700":
		add(h700)
	case "muos-h700-raw":
		add(h700Raw)
	case "keyboard":
		add(keyboard)
		add(gamepad)
	default:
		return nil, fmt.Errorf("unknown keymap: %q", name)
	}
	for key, code := range custom {
		b := Count
		for i, n := range names {
			if strings.EqualFold(n, key) {
				b = Button(i)
			}
		}
		if b == Count || code <= 0 || code > 0x2ff {
			return nil, fmt.Errorf("customKeymap: invalid entry %q: %d", key, code)
		}
		for old, x := range out {
			if x == b {
				delete(out, old)
			}
		}
		out[uint16(code)] = b
	}
	return out, nil
}

type source struct {
	device int
	code   uint16
}

// mapper turns raw events into held buttons.
type mapper struct {
	keys    map[uint16]Button
	down    map[source]Button
	latched Held // presses that have not been reported yet
}

func newMapper(keys map[uint16]Button) *mapper {
	return &mapper{keys: keys, down: map[source]Button{}}
}

// Sticks are ABS_X/Y, a d-pad may also report as the first hat.
func axisButtons(code uint16) (neg, pos Button, ok bool) {
	switch code {
	case 0, 16:
		return Left, Right, true
	case 1, 17:
		return Up, Down, true
	}
	return 0, 0, false
}

func (m *mapper) set(s source, b Button, on bool) {
	if on {
		m.down[s], m.latched[b] = b, true
	} else {
		delete(m.down, s)
	}
}

func (m *mapper) event(device int, typ, code uint16, value int32, axes []detect.AbsAxis) {
	switch typ {
	case evKey:
		if b, ok := m.keys[code]; ok && value != 2 {
			m.set(source{device, code}, b, value == 1)
		}
	case evAbs:
		neg, pos, ok := axisButtons(code)
		if !ok {
			return
		}
		for _, a := range axes {
			if a.Code != int(code) {
				continue
			}
			// Twice the distance from the centre; the middle half is dead.
			off := 2*int64(value) - int64(a.Min) - int64(a.Max)
			dead := (int64(a.Max) - int64(a.Min)) / 2
			// Key codes stay below 0x300, so these never collide with them.
			low, high := source{device, 0x1000 + 2*code}, source{device, 0x1001 + 2*code}
			m.set(low, neg, off < -dead)
			m.set(high, pos, off > dead)
		}
	}
}

// held reports what is down, including taps shorter than a frame.
func (m *mapper) held() Held {
	out := m.latched
	for _, b := range m.down {
		out[b] = true
	}
	m.latched = Held{}
	return out
}
