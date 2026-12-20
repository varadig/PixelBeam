//go:build !linux

package detect

import (
	"errors"
	"io"
	"time"
)

var errLinuxOnly = errors.New("only supported on Linux")

func (c *collector) kernel()       {}
func (c *collector) framebuffers() {}
func (c *collector) inputs()       {}

func diskSpace(string) (uint64, uint64, error) { return 0, 0, nil }

func FBTest(string, time.Duration) (Framebuffer, error) { return Framebuffer{}, errLinuxOnly }

func InputTest(io.Writer, time.Duration) error { return errLinuxOnly }

func MapInput(io.Writer, time.Duration) (map[string]Binding, error) { return nil, errLinuxOnly }
