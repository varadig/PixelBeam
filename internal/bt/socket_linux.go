package bt

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"slices"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

const channel = 22

// Supported reports whether there is a Bluetooth adapter.
func Supported() bool {
	_, err := os.Stat("/sys/class/bluetooth/hci0")
	return err == nil
}

// The kernel wants the address bytes in reverse order.
func hostOf(a [6]uint8) string {
	slices.Reverse(a[:])
	return hex.EncodeToString(a[:]) + suffix
}

func addressOf(host string) (a [6]uint8, err error) {
	b, err := hex.DecodeString(strings.TrimSuffix(host, suffix))
	if err != nil || len(b) != len(a) {
		return a, fmt.Errorf("bad Bluetooth address %q", host)
	}
	slices.Reverse(b)
	return [6]uint8(b), nil
}

type addr string

func (addr) Network() string  { return "rfcomm" }
func (a addr) String() string { return net.JoinHostPort(string(a), "0") }

// conn is a non-blocking socket in an os.File, which gives it deadlines.
type conn struct {
	f      *os.File
	remote addr
}

// wrap turns file errors into net errors: net/http cancels the request unless
// an expired deadline looks like a network timeout.
func wrap(op string, err error) error {
	if err == nil || err == io.EOF {
		return err
	}
	var pe *os.PathError
	if errors.As(err, &pe) {
		err = pe.Err
	}
	return &net.OpError{Op: op, Net: "rfcomm", Err: err}
}

func (c *conn) Read(p []byte) (int, error) {
	n, err := c.f.Read(p)
	return n, wrap("read", err)
}

func (c *conn) Write(p []byte) (int, error) {
	n, err := c.f.Write(p)
	return n, wrap("write", err)
}

func (c *conn) Close() error                       { return c.f.Close() }
func (c *conn) LocalAddr() net.Addr                { return addr("local" + suffix) }
func (c *conn) RemoteAddr() net.Addr               { return c.remote }
func (c *conn) SetDeadline(t time.Time) error      { return c.f.SetDeadline(t) }
func (c *conn) SetReadDeadline(t time.Time) error  { return c.f.SetReadDeadline(t) }
func (c *conn) SetWriteDeadline(t time.Time) error { return c.f.SetWriteDeadline(t) }

func socket() (int, error) {
	return unix.Socket(unix.AF_BLUETOOTH, unix.SOCK_STREAM|unix.SOCK_NONBLOCK|unix.SOCK_CLOEXEC, unix.BTPROTO_RFCOMM)
}

func dial(ctx context.Context, host string) (net.Conn, error) {
	to, err := addressOf(host)
	if err != nil {
		return nil, err
	}
	fd, err := socket()
	if err != nil {
		return nil, wrap("dial", err)
	}
	err = unix.Connect(fd, &unix.SockaddrRFCOMM{Addr: to, Channel: channel})
	if err != nil && err != unix.EINPROGRESS {
		unix.Close(fd)
		return nil, wrap("dial", err)
	}
	f := os.NewFile(uintptr(fd), host)
	if err := connected(ctx, f); err != nil {
		f.Close()
		return nil, wrap("dial", err)
	}
	return &conn{f, addr(host)}, nil
}

// connected waits for a non-blocking connect to finish.
func connected(ctx context.Context, f *os.File) error {
	stop := context.AfterFunc(ctx, func() { f.SetWriteDeadline(time.Unix(1, 0)) })
	defer stop()
	raw, err := f.SyscallConn()
	if err != nil {
		return err
	}
	var failed error
	err = raw.Write(func(fd uintptr) bool {
		p := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLOUT}}
		if n, err := unix.Poll(p, 0); err != nil || n == 0 {
			return false
		}
		code, err := unix.GetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_ERROR)
		if err != nil {
			failed = err
		} else if code != 0 {
			failed = unix.Errno(code)
		} else if p[0].Revents&(unix.POLLHUP|unix.POLLERR) != 0 {
			failed = unix.ECONNRESET
		}
		return true
	})
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return errors.Join(err, failed)
}

type listener struct{ f *os.File }

// Listen accepts the connections of other devices.
func Listen() (net.Listener, error) {
	fd, err := socket()
	if err != nil {
		return nil, wrap("listen", err)
	}
	err = unix.Bind(fd, &unix.SockaddrRFCOMM{Channel: channel})
	if err == nil {
		err = unix.Listen(fd, 4)
	}
	if err != nil {
		unix.Close(fd)
		return nil, wrap("listen", err)
	}
	return &listener{os.NewFile(uintptr(fd), "rfcomm")}, nil
}

func (l *listener) Accept() (net.Conn, error) {
	raw, err := l.f.SyscallConn()
	if err != nil {
		return nil, wrap("accept", err)
	}
	var fd int
	var from unix.Sockaddr
	var failed error
	err = raw.Read(func(s uintptr) bool {
		fd, from, failed = unix.Accept4(int(s), unix.SOCK_NONBLOCK|unix.SOCK_CLOEXEC)
		return failed != unix.EAGAIN
	})
	if err := errors.Join(err, failed); err != nil {
		return nil, wrap("accept", err)
	}
	host := "unknown" + suffix
	if a, ok := from.(*unix.SockaddrRFCOMM); ok {
		host = hostOf(a.Addr)
	}
	return &conn{os.NewFile(uintptr(fd), host), addr(host)}, nil
}

func (l *listener) Close() error   { return l.f.Close() }
func (l *listener) Addr() net.Addr { return addr("local" + suffix) }
