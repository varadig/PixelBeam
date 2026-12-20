package ui

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"rsc.io/qr"

	"pixelbeam/internal/ui/gfx"
	"pixelbeam/internal/ui/input"
)

const issueURL = "https://github.com/varadig/PixelBeam/issues/new"

// diagnostics are the rows of the debug menu; a new test only needs a row here.
var diagnostics = []struct {
	key  string
	open func(a *App) screen
}{
	{"buttonTest", func(a *App) screen { return newButtonTest(a) }},
	{"sendLog", func(a *App) screen { return a.newReport("Log", nil) }},
}

// ticker is a screen that changes without a button press.
type ticker interface{ tick(a *App, now time.Time) }

// ---- menu

type debugScreen struct{ list list }

func (s *debugScreen) items() *list { return &s.list }

func (s *debugScreen) header(a *App) string { return a.tr("debug") }

func (s *debugScreen) footer(a *App) string { return a.hints("hSelect", "hBack") }

func (s *debugScreen) press(a *App, b input.Button) {
	s.list.press(b, len(diagnostics), pageRows, a.now)
	switch b {
	case input.A:
		a.push(diagnostics[s.list.sel].open(a))
	case input.B:
		a.pop()
	}
}

func (s *debugScreen) draw(a *App, c gfx.Canvas, now time.Time) bool {
	return s.list.draw(c, bodyTop, a.body, len(diagnostics), func(i int) row { return row{text: a.tr(diagnostics[i].key)} }, now)
}

// ---- button test

const (
	testIdle  = 5 * time.Second  // after the last press
	testStart = 20 * time.Second // while nothing is pressed
)

var buttonNames = [input.Count]string{"up", "down", "left", "right", "a", "b", "x", "y", "l", "r", "start", "select"}

// buttonTest takes every button, as the mapping may be wrong: it ends by itself.
type buttonTest struct {
	presses []string
	end     time.Time
}

func newButtonTest(a *App) *buttonTest {
	if a.RawPresses != nil {
		a.RawPresses() // drop what was pressed before
	}
	return &buttonTest{end: a.now.Add(testStart)}
}

func (s *buttonTest) add(a *App, p ...string) {
	if len(p) == 0 {
		return
	}
	s.presses = append(s.presses, p...)
	s.end = a.now.Add(testIdle)
	a.dirty = true
}

func (s *buttonTest) press(a *App, b input.Button) {
	if a.RawPresses == nil {
		s.add(a, buttonNames[b])
	}
}

func (s *buttonTest) tick(a *App, now time.Time) {
	if a.RawPresses != nil {
		s.add(a, a.RawPresses()...)
	}
	if now.Before(s.end) {
		return
	}
	a.pop()
	a.push(a.newReport("Button test", s.presses))
}

func (s *buttonTest) header(a *App) string { return a.tr("buttonTest") }

func (s *buttonTest) footer(a *App) string { return "" }

func (s *buttonTest) draw(a *App, c gfx.Canvas, now time.Time) bool {
	y := paragraph(c, 12, 28, gfx.Width-24, a.tr("pressAll"), gfx.Regular)
	c.Text(12, y+4, gfx.Width-24, 0, fmt.Sprintf("%s: %d s", a.tr("testEnds"), int(s.end.Sub(now).Seconds())+1), gfx.Bold, gfx.Accent)
	paragraph(c, 12, y+28, gfx.Width-24, strings.Join(s.presses[max(0, len(s.presses)-24):], "  "), gfx.Small)
	return true
}

// ---- report

// reportScreen shows a QR code that opens a filled in GitHub issue on a phone,
// so the app needs no GitHub credentials.
type reportScreen struct{ picture *image.RGBA }

var private = regexp.MustCompile(`\b(\d{1,3}(\.\d{1,3}){3}|[0-9A-Fa-f]{2}(:[0-9A-Fa-f]{2}){5})\b`)

func (a *App) logLines() []string {
	data, err := os.ReadFile(filepath.Join(a.backend.Info().DataDir, "pixelbeam.log"))
	if err != nil {
		return nil
	}
	home, _ := os.UserHomeDir()
	var out []string
	for _, line := range strings.Split(string(data), "\n") {
		if line = strings.TrimSpace(line); line == "" || strings.HasPrefix(line, "button ") {
			continue
		}
		if len(home) > 1 {
			line = strings.ReplaceAll(line, home, "~")
		}
		line = private.ReplaceAllString(line, "x")
		out = append(out, line[:min(len(line), 120)])
	}
	return out[max(0, len(out)-20):]
}

// reportURL is the issue form with the newest log lines; skip drops the oldest.
func (a *App) reportURL(title string, presses, log []string, skip int) string {
	p := a.backend.Info()
	version := ""
	if p.Facts != nil {
		version = p.Facts.OSRelease["VERSION_ID"]
	}
	body := fmt.Sprintf("What happened?\n\n\n```\nPixelBeam %s, %s %s, %s\n", a.Version, p.OS.ID, version, p.Device.ID)
	if presses != nil {
		body += "buttons: " + strings.Join(presses, " ") + "\n"
	}
	body += strings.Join(log[min(skip, len(log)):], "\n") + "\n```"
	return issueURL + "?" + url.Values{"title": {title + ": " + p.Device.ID}, "body": {body}}.Encode()
}

func (a *App) newReport(title string, presses []string) screen {
	log := a.logLines()
	// Smaller modules than 2 pixels cannot be scanned from the small screens.
	const quiet, limit = 4, gfx.Height / 2
	var code *qr.Code
	for skip := 0; ; skip++ {
		c, err := qr.Encode(a.reportURL(title, presses, log, skip), qr.L)
		if err == nil && c.Size+2*quiet <= limit {
			code = c
			break
		}
		if skip >= len(log) {
			// Only a very long button list gets here: keep its end.
			if len(presses) == 0 {
				return &errorScreen{a.tr("reportTooLong")}
			}
			presses = presses[1+len(presses)/4:]
		}
	}
	img := image.NewRGBA(image.Rect(0, 0, gfx.Width, gfx.Height))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	scale := gfx.Height / (code.Size + 2*quiet)
	side := code.Size * scale
	left, top := gfx.Width-side-quiet*scale, (gfx.Height-side)/2
	for y := range code.Size {
		for x := range code.Size {
			if code.Black(x, y) {
				r := image.Rect(left+x*scale, top+y*scale, left+(x+1)*scale, top+(y+1)*scale)
				draw.Draw(img, r, image.NewUniform(color.Black), image.Point{}, draw.Src)
			}
		}
	}
	return &reportScreen{img}
}

func (s *reportScreen) header(a *App) string { return "" }

func (s *reportScreen) footer(a *App) string { return "" }

func (s *reportScreen) press(a *App, b input.Button) {
	if b == input.A || b == input.B {
		a.pop()
	}
}

// draw covers the whole screen: the code needs all of its height.
func (s *reportScreen) draw(a *App, c gfx.Canvas, _ time.Time) bool {
	c.Picture(s.picture)
	// The room left of the code, inside its quiet zone.
	width := 0
	for width < gfx.Width && s.picture.RGBAAt(width, gfx.Height/2).R == 0xff {
		width++
	}
	if width > 40 {
		y := 12
		for _, word := range strings.Fields(a.tr("scan")) {
			c.Text(4, y, width-6, 0, word, gfx.Small, gfx.Background)
			y += 14
		}
	}
	return false
}
