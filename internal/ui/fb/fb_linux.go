package fb

import (
	"fmt"
	"image"
	"os"
	"syscall"

	"pixelbeam/internal/detect"
)

const (
	kdSetMode  = 0x4B3A
	kdText     = 0
	kdGraphics = 1
)

type Display struct {
	f   *os.File
	tty *os.File
	mem []byte
	r   *renderer
}

// Open maps the framebuffer for an image of the given size.
func Open(device string, src image.Point, rotation int) (*Display, error) {
	f, err := os.OpenFile(device, os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	d := &Display{f: f}
	info, err := detect.ReadFramebuffer(f)
	if err == nil {
		d.r, err = newRenderer(info, src, rotation)
	}
	if err == nil {
		d.mem, err = syscall.Mmap(int(f.Fd()), 0, int(info.MemLen), syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED)
		if err != nil {
			err = fmt.Errorf("mmap %s: %w", device, err)
		}
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	d.graphics()
	return d, nil
}

// graphics stops the text console from drawing its cursor over us. It is not
// possible everywhere (no VT, or no permission), and then nothing is lost.
func (d *Display) graphics() {
	for _, name := range []string{"/dev/tty", "/dev/tty0"} {
		tty, err := os.OpenFile(name, os.O_RDWR, 0)
		if err != nil {
			continue
		}
		if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, tty.Fd(), kdSetMode, kdGraphics); errno == 0 {
			d.tty = tty
			return
		}
		tty.Close()
	}
}

// pages: the panel may be showing any of them, as with muOS's double buffer.
func (d *Display) pages(yield func([]byte)) {
	info := d.r.info
	size := int(info.Height) * int(info.Stride)
	for p := range max(1, int(info.VirtHeight/info.Height)) {
		if (p+1)*size <= len(d.mem) {
			yield(d.mem[p*size : (p+1)*size])
		}
	}
}

// Show draws the rows of img that changed.
func (d *Display) Show(img *image.RGBA) {
	rows := d.r.update(img)
	stride := int(d.r.info.Stride)
	d.pages(func(page []byte) {
		for _, y := range rows {
			copy(page[y*stride:(y+1)*stride], d.r.frame[y*stride:])
		}
	})
}

// Refresh rewrites the whole frame, in case something else drew on the screen.
func (d *Display) Refresh() {
	d.pages(func(page []byte) { copy(page, d.r.frame) })
}

// Close blanks the screen and gives the console back.
func (d *Display) Close() {
	clear(d.mem)
	syscall.Munmap(d.mem)
	if d.tty != nil {
		syscall.Syscall(syscall.SYS_IOCTL, d.tty.Fd(), kdSetMode, kdText)
		d.tty.Close()
	}
	d.f.Close()
}
