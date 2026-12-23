package main

import "strings"

// bootMark tells our line from the others in a script of the user's.
const bootMark = "# pixelbeam"

// withStart returns a shell script with the line that starts the background
// service: before the line that starts EmulationStation, else at the end. With
// on false the line is removed.
func withStart(script, command string, on bool) string {
	var out []string
	for _, l := range strings.Split(strings.TrimRight(script, "\n"), "\n") {
		if !strings.Contains(l, bootMark) {
			out = append(out, l)
		}
	}
	if script == "" {
		out = nil
	}
	if on {
		line := command + " " + bootMark
		at := len(out)
		for i, l := range out {
			if t := strings.TrimSpace(l); !strings.HasPrefix(t, "#") && strings.Contains(t, "emulationstation") {
				at = i
				break
			}
		}
		out = append(out[:at], append([]string{line}, out[at:]...)...)
	}
	if len(out) == 0 {
		return ""
	}
	return strings.Join(out, "\n") + "\n"
}
