//go:build !windows

package main

import (
	"fmt"
	"os"
	"syscall"

	"pixelbeam/internal/netplay"
)

// play runs the game and then this program again, in the same process, so that
// the launcher that started us keeps waiting. What went wrong is handed over in
// the environment, for the interface to show.
func play(r *netplay.Runtime, s *netplay.Session) error {
	if r == nil || s == nil {
		return nil
	}
	out, err := r.Run(*s, os.Stderr)
	if err != nil {
		fmt.Fprintln(os.Stderr, "game:", err)
	}
	if n := noticeFor(out, err); n != "" {
		os.Setenv(noticeVar, n)
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return syscall.Exec(exe, os.Args, os.Environ())
}
