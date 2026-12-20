//go:build !linux

package bt

import (
	"context"
	"net"
)

func Supported() bool { return false }

func Listen() (net.Listener, error) { return nil, ErrUnsupported }

func dial(context.Context, string) (net.Conn, error) { return nil, ErrUnsupported }

func Scan() ([]string, error) { return nil, ErrUnsupported }

func Enable() (uint32, error) { return 0, ErrUnsupported }

func Restore(uint32) error { return ErrUnsupported }
