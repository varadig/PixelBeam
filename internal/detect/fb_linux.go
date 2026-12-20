package detect

import (
	"errors"
	"fmt"
	"os"
	"syscall"
	"time"
	"unsafe"
)

const (
	fbioGetVScreenInfo = 0x4600
	fbioGetFScreenInfo = 0x4602
)

type fbBitfield struct{ Offset, Length, MSBRight uint32 }

type fbVar struct {
	XRes, YRes, XResVirtual, YResVirtual, XOffset, YOffset, BPP, Grayscale uint32
	Red, Green, Blue, Transp                                               fbBitfield
	NonStd, Activate, Height, Width, AccelFlags                            uint32
	PixClock, Left, Right, Upper, Lower, HSync, VSync, Sync, VMode         uint32
	Rotate, Colorspace                                                     uint32
	_                                                                      [4]uint32
}

type fbFix struct {
	ID                             [16]byte
	SMemStart                      uintptr
	SMemLen, Type, TypeAux, Visual uint32
	XPanStep, YPanStep, YWrapStep  uint16
	LineLength                     uint32
	MMIOStart                      uintptr
	MMIOLen, Accel                 uint32
	Capabilities                   uint16
	_                              [2]uint16
}

// ReadFramebuffer queries the geometry and pixel format of an open fb device.
func ReadFramebuffer(f *os.File) (Framebuffer, error) {
	var v fbVar
	var x fbFix
	if err := ioctl(f, fbioGetVScreenInfo, uintptr(unsafe.Pointer(&v))); err != nil {
		return Framebuffer{}, fmt.Errorf("FBIOGET_VSCREENINFO: %w", err)
	}
	if err := ioctl(f, fbioGetFScreenInfo, uintptr(unsafe.Pointer(&x))); err != nil {
		return Framebuffer{}, fmt.Errorf("FBIOGET_FSCREENINFO: %w", err)
	}
	return Framebuffer{
		Device: f.Name(), ID: cstr(x.ID[:]),
		Width: v.XRes, Height: v.YRes, VirtWidth: v.XResVirtual, VirtHeight: v.YResVirtual,
		XOffset: v.XOffset, YOffset: v.YOffset, BPP: v.BPP, Stride: x.LineLength,
		MemLen: x.SMemLen, Rotate: v.Rotate,
		Red:   Bitfield{v.Red.Offset, v.Red.Length},
		Green: Bitfield{v.Green.Offset, v.Green.Length},
		Blue:  Bitfield{v.Blue.Offset, v.Blue.Length},
		Alpha: Bitfield{v.Transp.Offset, v.Transp.Length},
	}, nil
}

// FBTest draws the test pattern for the given time, then restores the screen.
func FBTest(device string, d time.Duration) (Framebuffer, error) {
	f, err := os.OpenFile(device, os.O_RDWR, 0)
	if err != nil {
		return Framebuffer{}, err
	}
	defer f.Close()
	fb, err := ReadFramebuffer(f)
	if err != nil {
		return fb, err
	}
	mem, err := syscall.Mmap(int(f.Fd()), 0, int(fb.MemLen), syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED)
	if err != nil {
		return fb, fmt.Errorf("mmap: %w", err)
	}
	defer syscall.Munmap(mem)

	frame, err := testPattern(fb)
	if err != nil {
		return fb, err
	}
	start := int(fb.YOffset)*int(fb.Stride) + int(fb.XOffset)*int(fb.BPP/8)
	if start >= len(mem) {
		return fb, errors.New("visible area is outside the mapped memory")
	}
	view := mem[start:]
	saved := append([]byte(nil), view[:min(len(view), len(frame))]...)
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		copy(view, frame)
	}
	copy(view, saved)
	return fb, nil
}
