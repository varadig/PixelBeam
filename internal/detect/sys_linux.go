package detect

import (
	"os"
	"path/filepath"
	"syscall"
)

func (c *collector) kernel() {
	var u syscall.Utsname
	if err := syscall.Uname(&u); err != nil {
		c.fail("uname", err)
		return
	}
	c.f.Kernel = Kernel{cstr(u.Sysname[:]), cstr(u.Release[:]), cstr(u.Version[:]), cstr(u.Machine[:])}
}

func (c *collector) framebuffers() {
	devs, _ := filepath.Glob("/dev/fb[0-9]*")
	for _, d := range devs {
		f, err := os.Open(d)
		if err != nil {
			c.fail(d, err)
			continue
		}
		fb, err := ReadFramebuffer(f)
		f.Close()
		if err != nil {
			c.fail(d, err)
			continue
		}
		c.f.Framebuffers = append(c.f.Framebuffers, fb)
	}
}

func (c *collector) inputs() {
	devs, _ := filepath.Glob("/dev/input/event*")
	for _, d := range devs {
		f, err := os.Open(d)
		if err != nil {
			c.fail(d, err)
			continue
		}
		dev, err := ReadInputDevice(f)
		f.Close()
		if err != nil {
			c.fail(d, err)
			continue
		}
		c.f.Inputs = append(c.f.Inputs, dev)
	}
}

func diskSpace(p string) (total, free uint64, err error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(p, &st); err != nil {
		return 0, 0, err
	}
	return uint64(st.Blocks) * uint64(st.Bsize), uint64(st.Bavail) * uint64(st.Bsize), nil
}

func ioctl(f *os.File, req uintptr, arg uintptr) error {
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), req, arg); errno != 0 {
		return errno
	}
	return nil
}
