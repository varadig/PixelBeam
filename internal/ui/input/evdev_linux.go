package input

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"unsafe"

	"pixelbeam/internal/detect"
)

// input_event starts with a timeval of two longs: 8 bytes on armv6, 16 on arm64.
const timevalSize = 2 * int(unsafe.Sizeof(uintptr(0)))

// Reader follows every input device that has a mapped button. The devices are
// not grabbed: the frontend is not running while we are, and the system's own
// hotkeys keep working.
type Reader struct {
	mu    sync.Mutex
	m     *mapper
	files []*os.File
	raw   []string
}

// Open follows the devices with the buttons of the named layout.
func Open(layout string, custom map[string]int) (*Reader, error) {
	paths, _ := filepath.Glob("/dev/input/event*")
	var problems []error
	var files []*os.File
	var devices []detect.InputDevice
	for _, path := range paths {
		f, err := os.Open(path)
		if err != nil {
			problems = append(problems, err)
			continue
		}
		dev, err := detect.ReadInputDevice(f)
		if err != nil {
			problems = append(problems, err)
		}
		files, devices = append(files, f), append(devices, dev)
	}
	keys, err := Keymap(layoutFor(layout, devices), custom)
	if err != nil {
		for _, f := range files {
			f.Close()
		}
		return nil, err
	}
	r := &Reader{m: newMapper(keys)}
	for i, f := range files {
		usable := false
		for _, code := range devices[i].Keys {
			if _, ok := keys[uint16(code)]; ok {
				usable = true
			}
		}
		if !usable {
			f.Close()
			continue
		}
		r.files = append(r.files, f)
		go r.read(len(r.files)-1, f, devices[i])
	}
	if len(r.files) == 0 {
		return nil, errors.Join(append([]error{errors.New("no usable input device")}, problems...)...)
	}
	return r, nil
}

func (r *Reader) read(device int, f *os.File, dev detect.InputDevice) {
	buf := make([]byte, timevalSize+8)
	for {
		if _, err := io.ReadFull(f, buf); err != nil {
			return
		}
		typ := binary.NativeEndian.Uint16(buf[timevalSize:])
		code := binary.NativeEndian.Uint16(buf[timevalSize+2:])
		value := int32(binary.NativeEndian.Uint32(buf[timevalSize+4:]))
		// For bug reports about wrong buttons. Codes below BTN_MISC are
		// keyboard keys: logging those would record what the user types.
		pressed := typ == evKey && value == 1 && code >= 0x100
		if pressed {
			name := "unmapped"
			if b, ok := r.m.keys[code]; ok {
				name = names[b]
			}
			fmt.Fprintf(os.Stderr, "button %d (%s) on %q\n", code, name, dev.Name)
		}
		r.mu.Lock()
		if pressed && len(r.raw) < 64 {
			name := "?"
			if b, ok := r.m.keys[code]; ok {
				name = names[b]
			}
			r.raw = append(r.raw, fmt.Sprintf("%d=%s", code, name))
		}
		r.m.event(device, typ, code, value, dev.Abs)
		r.mu.Unlock()
	}
}

func (r *Reader) Held() Held {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.m.held()
}

// Presses drains the codes of the buttons pressed since the last call.
func (r *Reader) Presses() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := r.raw
	r.raw = nil
	return out
}

func (r *Reader) Close() {
	for _, f := range r.files {
		f.Close()
	}
}
