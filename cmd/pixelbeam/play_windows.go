package main

import (
	"fmt"
	"os"
	"os/exec"

	"pixelbeam/internal/netplay"
)

// play runs the game and then starts this program again: there is no way to
// replace the process, so the new one takes over as this one ends.
func play(r *netplay.Runtime, s *netplay.Session) error {
	if r == nil || s == nil {
		return nil
	}
	out, err := r.Run(*s, os.Stderr)
	if err != nil {
		fmt.Fprintln(os.Stderr, "game:", err)
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, os.Args[1:]...)
	cmd.Env = os.Environ()
	if n := noticeFor(out, err); n != "" {
		cmd.Env = append(cmd.Env, noticeVar+"="+n)
	}
	return cmd.Start()
}
