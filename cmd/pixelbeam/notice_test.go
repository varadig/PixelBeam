package main

import (
	"errors"
	"os/exec"
	"testing"

	"pixelbeam/internal/netplay"
)

func TestNoticeFor(t *testing.T) {
	exit := exec.Command("sh", "-c", "exit 1").Run()
	if _, ok := exit.(*exec.ExitError); !ok {
		exit = &exec.ExitError{}
	}
	for name, c := range map[string]struct {
		out  netplay.Outcome
		err  error
		want string
	}{
		"good game, muOS exit code": {netplay.Outcome{Seen: true, Joined: true}, exit, ""},
		"no link":                   {netplay.Outcome{Seen: true, Reason: "Different cores."}, exit, "playNoLink|Different cores."},
		"mismatch":                  {netplay.Outcome{Seen: true, Joined: true, Mismatch: true}, exit, "playMismatch|"},
		"could not start":           {netplay.Outcome{}, errors.New("no such core"), "playFailed|no such core"},
		"nothing to read":           {netplay.Outcome{}, exit, ""},
		"nothing to read, ok":       {netplay.Outcome{}, nil, ""},
	} {
		if got := noticeFor(c.out, c.err); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}
