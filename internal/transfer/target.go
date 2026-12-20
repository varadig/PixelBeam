package transfer

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"pixelbeam/internal/library"
	"pixelbeam/internal/systems"
)

// Layout is what is needed to decide where a downloaded game goes.
type Layout struct {
	Roots     []string
	Folders   map[string][]string // the platform's folder names per system
	Overrides map[string]string   // config systemOverrides
	Local     []library.Game
	MuOS      bool
}

// Target picks the folder for a system: the configured override, else the
// mapped folder holding the most games, else the platform default.
func (l Layout) Target(system string) (dir, warning string, err error) {
	if len(l.Roots) == 0 {
		return "", "", errors.New("no ROM folder")
	}
	counts := map[string]int{}
	for _, g := range l.Local {
		counts[g.Dir]++
	}
	// New folders go where the user keeps the games.
	primary, best := l.Roots[0], -1
	for _, root := range l.Roots {
		n := 0
		for dir, c := range counts {
			if filepath.Dir(dir) == filepath.Clean(root) {
				n += c
			}
		}
		if n > best {
			primary, best = root, n
		}
	}

	if name := l.Overrides[system]; name != "" {
		if !safeFolder(name) {
			return "", "", fmt.Errorf("invalid systemOverrides folder name: %q", name)
		}
		for _, root := range l.Roots {
			if isDir(filepath.Join(root, name)) {
				return filepath.Join(root, name), "", nil
			}
		}
		return filepath.Join(primary, name), "", nil
	}

	fallback := systems.DefaultFolder(l.Folders, system)
	best = -1
	for _, root := range l.Roots {
		entries, _ := os.ReadDir(root)
		for _, e := range entries {
			p := filepath.Join(root, e.Name())
			if !safeFolder(e.Name()) || !isDir(p) || systems.Lookup(l.Folders, e.Name()) != system {
				continue
			}
			// Among equally full folders the default name and the main root win.
			score := counts[p] * 4
			if strings.EqualFold(e.Name(), fallback) {
				score += 2
			}
			if root == primary {
				score++
			}
			if score > best {
				dir, best = p, score
			}
		}
	}
	if dir != "" {
		return dir, "", nil
	}
	if !safeFolder(fallback) {
		return "", "", fmt.Errorf("unusable folder name: %q", fallback)
	}
	if l.MuOS {
		warning = fmt.Sprintf("New folder (%s) – assign a core to it in muOS.", fallback)
	}
	return filepath.Join(primary, fallback), warning, nil
}

func isDir(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

// safeFolder rejects anything but a plain folder name. "ports" holds launch
// scripts, which a peer must never be able to write.
func safeFolder(name string) bool {
	return safeSegment(name) && !slices.Contains([]string{"ports"}, strings.ToLower(name))
}

func safeSegment(s string) bool {
	// Trailing dots and spaces are dropped by FAT, which would turn "ports."
	// into "ports".
	return s != "" && !strings.HasPrefix(s, ".") && !strings.ContainsAny(s, "/\\\x00") &&
		strings.TrimRight(s, ". ") == s && filepath.IsLocal(s)
}

// localName turns a peer's relative path into one that is safe to create, also
// on the FAT and exFAT cards.
func localName(rel string) (string, error) {
	parts := strings.Split(rel, "/")
	for i, p := range parts {
		p = strings.Map(func(r rune) rune {
			if r < 0x20 || strings.ContainsRune(`:*?"<>|`, r) {
				return '_'
			}
			return r
		}, p)
		if !safeSegment(p) {
			return "", fmt.Errorf("unsafe file name: %q", rel)
		}
		parts[i] = p
	}
	return filepath.Join(parts...), nil
}
