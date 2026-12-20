package input

import (
	"encoding/binary"
	"errors"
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
}

func Open(keys map[uint16]Button) (*Reader, error) {
	r := &Reader{m: newMapper(keys)}
	paths, _ := filepath.Glob("/dev/input/event*")
	var problems []error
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
		usable := false
		for _, code := range dev.Keys {
			if _, ok := keys[uint16(code)]; ok {
				usable = true
			}
		}
		if !usable {
			f.Close()
			continue
		}
		r.files = append(r.files, f)
		go r.read(len(r.files)-1, f, dev.Abs)
	}
	if len(r.files) == 0 {
		return nil, errors.Join(append([]error{errors.New("no usable input device")}, problems...)...)
	}
	return r, nil
}

func (r *Reader) read(device int, f *os.File, axes []detect.AbsAxis) {
	buf := make([]byte, timevalSize+8)
	for {
		if _, err := io.ReadFull(f, buf); err != nil {
			return
		}
		r.mu.Lock()
		r.m.event(device,
			binary.NativeEndian.Uint16(buf[timevalSize:]),
			binary.NativeEndian.Uint16(buf[timevalSize+2:]),
			int32(binary.NativeEndian.Uint32(buf[timevalSize+4:])), axes)
		r.mu.Unlock()
	}
}

func (r *Reader) Held() Held {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.m.held()
}

func (r *Reader) Close() {
	for _, f := range r.files {
		f.Close()
	}
}
