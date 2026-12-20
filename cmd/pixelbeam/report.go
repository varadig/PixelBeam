package main

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"pixelbeam/internal/library"
	"pixelbeam/internal/platform"
	"pixelbeam/internal/systems"
)

func report(w io.Writer, p *platform.Platform) {
	f := p.Facts
	fmt.Fprintf(w, "Machine:    %s (%s, %d MB)\n", f.DeviceTreeModel, f.Arch(), f.MemTotalKB/1024)
	fmt.Fprintf(w, "System:     %s\n", f.OSRelease["PRETTY_NAME"])
	fmt.Fprintf(w, "OS profile: %s (%s)\n", p.OS.ID, p.OS.Name)
	fmt.Fprintf(w, "Device:     %s (%s), %d×%d, keymap: %s\n",
		p.Device.ID, p.Device.Name, p.Device.Display.Width, p.Device.Display.Height, p.Device.Input.Keymap)
	fmt.Fprintf(w, "Score:      %d\n", p.Score)
	fmt.Fprintf(w, "Data dir:   %s\n", p.DataDir)

	fmt.Fprintln(w, "\nConditions checked:")
	for _, r := range p.Results {
		fmt.Fprintf(w, "  %s (score: %d, matches: %s)\n", r.ID, r.Score, yesNo(r.Eligible))
		for _, c := range r.Conditions {
			mark, kind := "-", "any"
			if c.OK {
				mark = "+"
			}
			if c.Required {
				kind = "required"
			}
			fmt.Fprintf(w, "    %s [%s] %s\n", mark, kind, c.Text)
		}
	}

	fmt.Fprintln(w, "\nROM roots:")
	for _, r := range p.RomRoots {
		fmt.Fprintln(w, " ", r)
	}
	fmt.Fprintln(w, "\nSystem folders:")
	ids := make([]string, 0, len(p.Systems))
	for id := range p.Systems {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		fmt.Fprintf(w, "  %-12s %s\n", id, strings.Join(p.Systems[id], ", "))
	}
	warnings(w, p.Warnings)
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func warnings(w io.Writer, list []string) {
	if len(list) > 0 {
		fmt.Fprintln(w, "\nWarnings:")
		for _, x := range list {
			fmt.Fprintln(w, " !", x)
		}
	}
}

func scan(w io.Writer, p *platform.Platform, asJSON bool) error {
	games, problems := library.Scan(p.RomRoots, library.Options{Folders: p.OS.SystemFolders, Extensions: p.Extensions})
	if asJSON {
		return writeJSON(w, games)
	}
	var total int64
	for i := 0; i < len(games); {
		id := games[i].System
		j, size := i, int64(0)
		for ; j < len(games) && games[j].System == id; j++ {
			size += games[j].TotalSize
		}
		s, _ := systems.Get(id)
		fmt.Fprintf(w, "\n%s [%s] – %d games, %s\n", s.Name, id, j-i, human(size))
		for _, g := range games[i:j] {
			fmt.Fprintf(w, "  %-50s %10s  %d files\n", g.Title, human(g.TotalSize), len(g.Files))
		}
		total += size
		i = j
	}
	fmt.Fprintf(w, "\nTotal: %d games, %s\n", len(games), human(total))
	warnings(w, append(p.Warnings, problems...))
	return nil
}

func human(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}
