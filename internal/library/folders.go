package library

import (
	"os"
	"path/filepath"
	"slices"

	"pixelbeam/internal/systems"
)

// CreateFolders makes a folder for every known system in a ROM root, so that it
// is clear where the games go. A root that has folders already is left alone:
// it is arranged, and a folder removed on purpose should not come back. The
// names are those a download would create.
func CreateFolders(root string, platform map[string][]string) error {
	entries, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(entries, func(e os.DirEntry) bool { return e.IsDir() }) {
		return nil
	}
	_, err = AddFolders(root, platform)
	return err
}

// AddFolders makes the folder of every known system that the root lacks, and
// returns how many it made. A system whose games are in a folder of another
// name, such as "genesis" for "megadrive", is not given a second one.
func AddFolders(root string, platform map[string][]string) (int, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return 0, err
	}
	have := map[string]bool{}
	for _, e := range entries {
		if e.IsDir() {
			have[systems.Lookup(platform, e.Name())] = true
		}
	}
	n := 0
	for _, id := range systems.IDs() {
		if have[id] {
			continue
		}
		if err := os.MkdirAll(filepath.Join(root, systems.DefaultFolder(platform, id)), 0o755); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
