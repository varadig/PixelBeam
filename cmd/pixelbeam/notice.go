package main

import (
	"errors"
	"os"
	"os/exec"
	"strings"

	"pixelbeam/internal/netplay"
	"pixelbeam/internal/ui"
)

const noticeVar = "PIXELBEAM_NOTICE"

// showNotice passes on what the program that ran before us left behind.
func showNotice(app *ui.App) {
	key, detail, _ := strings.Cut(os.Getenv(noticeVar), "|")
	os.Unsetenv(noticeVar)
	if key != "" {
		app.Notice(key, detail)
	}
}

// noticeFor says what to tell the user after a game, "key|detail", or "" when
// all is well or cannot be told. A failing exit code alone proves nothing: the
// launcher of muOS ends with 1 after a good game.
func noticeFor(out netplay.Outcome, err error) string {
	var exit *exec.ExitError
	switch {
	case out.Mismatch:
		return "playMismatch|"
	case out.Joined:
		return ""
	case err != nil && !errors.As(err, &exit):
		return "playFailed|" + err.Error()
	case out.Seen:
		return "playNoLink|" + out.Reason
	}
	return ""
}
