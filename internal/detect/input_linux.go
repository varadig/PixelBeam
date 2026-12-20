package detect

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
	"unsafe"
)

const (
	keyMax = 0x2ff
	absMax = 0x3f

	// input_event starts with a timeval of two longs: 8 bytes on armv6, 16 on arm64.
	timevalSize = 2 * int(unsafe.Sizeof(uintptr(0)))
	eventSize   = timevalSize + 8

	eviocGrab = 0x40044590
)

func eviocRead(nr, size uintptr) uintptr { return 2<<30 | size<<16 | 'E'<<8 | nr }

func evString(f *os.File, nr uintptr) string {
	var buf [256]byte
	if ioctl(f, eviocRead(nr, uintptr(len(buf))), uintptr(unsafe.Pointer(&buf))) != nil {
		return ""
	}
	return cstr(buf[:])
}

func evBits(f *os.File, ev uintptr, last int) ([]int, error) {
	buf := make([]byte, last/8+1)
	if err := ioctl(f, eviocRead(0x20+ev, uintptr(len(buf))), uintptr(unsafe.Pointer(&buf[0]))); err != nil {
		return nil, err
	}
	var codes []int
	for i := range last + 1 {
		if buf[i/8]&(1<<(i%8)) != 0 {
			codes = append(codes, i)
		}
	}
	return codes, nil
}

// ReadInputDevice queries the name and capabilities of an open evdev device.
func ReadInputDevice(f *os.File) (InputDevice, error) {
	d := InputDevice{Path: f.Name(), Name: evString(f, 0x06), Phys: evString(f, 0x07)}
	var id [4]uint16
	if err := ioctl(f, eviocRead(0x02, unsafe.Sizeof(id)), uintptr(unsafe.Pointer(&id))); err != nil {
		return d, fmt.Errorf("EVIOCGID: %w", err)
	}
	d.Bus, d.Vendor, d.Product = id[0], id[1], id[2]
	var err error
	if d.Keys, err = evBits(f, evKey, keyMax); err != nil {
		return d, fmt.Errorf("EVIOCGBIT key: %w", err)
	}
	axes, err := evBits(f, evAbs, absMax)
	if err != nil {
		return d, fmt.Errorf("EVIOCGBIT abs: %w", err)
	}
	for _, code := range axes {
		var info struct{ Value, Min, Max, Fuzz, Flat, Res int32 }
		if err := ioctl(f, eviocRead(0x40+uintptr(code), unsafe.Sizeof(info)), uintptr(unsafe.Pointer(&info))); err != nil {
			return d, fmt.Errorf("EVIOCGABS %d: %w", code, err)
		}
		d.Abs = append(d.Abs, AbsAxis{code, info.Min, info.Max, info.Flat})
	}
	return d, nil
}

// openInputs grabs every input device and streams their key and axis events.
// The returned function releases them.
func openInputs(w io.Writer) (<-chan event, func(), error) {
	paths, _ := filepath.Glob("/dev/input/event*")
	events := make(chan event, 64)
	var files []*os.File
	closeAll := func() {
		for _, f := range files {
			f.Close()
		}
	}
	for _, p := range paths {
		f, err := os.Open(p)
		if err != nil {
			fmt.Fprintf(w, "%s: %v\n", p, err)
			continue
		}
		dev, err := ReadInputDevice(f)
		if err != nil {
			fmt.Fprintf(w, "%s: %v\n", p, err)
		}
		fmt.Fprintf(w, "%s  %q  keys=%v abs=%+v\n", p, dev.Name, dev.Keys, dev.Abs)
		if len(dev.Keys) == 0 && len(dev.Abs) == 0 {
			f.Close()
			continue
		}
		// Keeps the frontend from reacting to the buttons; released on close.
		if err := ioctl(f, eviocGrab, 1); err != nil {
			fmt.Fprintf(w, "%s: grab: %v\n", p, err)
		}
		files = append(files, f)
		go readEvents(f, dev, events)
	}
	if len(files) == 0 {
		return nil, nil, fmt.Errorf("no readable input device (try with sudo)")
	}
	return events, closeAll, nil
}

// InputTest prints the capabilities of every input device, then their raw key
// and axis events until d elapses.
func InputTest(w io.Writer, d time.Duration) error {
	events, closeAll, err := openInputs(w)
	if err != nil {
		return err
	}
	defer closeAll()
	fmt.Fprintf(w, "\nPress the buttons one by one (%s)...\n", d)
	timeout := time.After(d)
	for {
		select {
		case e := <-events:
			kind := "EV_KEY"
			if e.typ == evAbs {
				kind = "EV_ABS"
			}
			fmt.Fprintf(w, "%s  %s code=%d value=%d\n", e.dev.Path, kind, e.code, e.value)
		case <-timeout:
			return nil
		}
	}
}

// MapInput asks for the buttons one by one and records what each one sends.
func MapInput(w io.Writer, perButton time.Duration) (map[string]Binding, error) {
	events, closeAll, err := openInputs(w)
	if err != nil {
		return nil, err
	}
	defer closeAll()
	return mapButtons(w, events, perButton, 400*time.Millisecond), nil
}

func readEvents(f *os.File, dev InputDevice, out chan<- event) {
	buf := make([]byte, eventSize)
	for {
		if _, err := io.ReadFull(f, buf); err != nil {
			return
		}
		e := event{
			dev:   dev,
			typ:   binary.NativeEndian.Uint16(buf[timevalSize:]),
			code:  binary.NativeEndian.Uint16(buf[timevalSize+2:]),
			value: int32(binary.NativeEndian.Uint32(buf[timevalSize+4:])),
		}
		if (e.typ == evKey && e.value != 2) || e.typ == evAbs {
			out <- e
		}
	}
}
