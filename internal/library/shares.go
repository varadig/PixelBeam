package library

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"pixelbeam/internal/systems"
)

// Share is a folder picked by the user. With an empty System it is either a
// system folder, recognised by its name, or a root of such folders.
type Share struct {
	Path   string `json:"path"`
	System string `json:"system"`
}

type ShareReport struct {
	Games   int      `json:"games"`
	Skipped []string `json:"skipped"` // subfolders of no known system
	Missing bool     `json:"missing"`
}

// ScanShares returns the games of the shared folders and a report for each.
// Unlike Scan it leaves unknown folders and programs out: a shared disk holds
// other files too.
func ScanShares(shares []Share, o Options) ([]Game, []ShareReport, []string) {
	o.noPrograms = true
	games := []Game{}
	reports := make([]ShareReport, len(shares))
	var warnings []string
	seen := map[string]bool{}
	for i, share := range shares {
		report := &reports[i]
		report.Skipped = []string{}
		add := func(dir, name, id string) {
			found, problems := scanFolder(dir, name, id, o)
			warnings = append(warnings, problems...)
			for _, g := range found {
				if !seen[g.ID] {
					seen[g.ID] = true
					games = append(games, g)
					report.Games++
				}
			}
		}
		root := filepath.Clean(share.Path)
		if info, err := os.Stat(root); err != nil || !info.IsDir() {
			report.Missing = true
			warnings = append(warnings, "shared folder does not exist: "+share.Path)
			continue
		}
		name := filepath.Base(root)
		if share.System != "" {
			add(root, name, share.System)
			continue
		}
		if id := systems.Lookup(o.Folders, name); known(id) {
			add(root, name, id)
			continue
		}
		dirs, err := os.ReadDir(root)
		if err != nil {
			warnings = append(warnings, err.Error())
			continue
		}
		linked := aliasLinks(root, dirs)
		for _, d := range dirs {
			sub := d.Name()
			dir := filepath.Join(root, sub)
			if linked[sub] || strings.HasPrefix(sub, ".") || slices.Contains(skipRoots, strings.ToLower(sub)) {
				continue
			}
			if info, err := os.Stat(dir); err != nil || !info.IsDir() {
				continue
			}
			if id := systems.Lookup(o.Folders, sub); known(id) {
				add(dir, sub, id)
			} else {
				report.Skipped = append(report.Skipped, sub)
			}
		}
	}
	sortGames(games)
	return games, reports, warnings
}

func known(id string) bool {
	_, ok := systems.Get(id)
	return ok
}
