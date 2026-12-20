// Package library indexes the games under the ROM roots.
package library

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"pixelbeam/internal/systems"
)

type File struct {
	Path string `json:"path"` // relative to the system folder, with "/"
	Size int64  `json:"size"`
}

type Game struct {
	ID        string `json:"id"`
	System    string `json:"system"`
	Folder    string `json:"folder"`
	Title     string `json:"title"`
	Files     []File `json:"files"`
	TotalSize int64  `json:"totalSize"`
	MTime     int64  `json:"mtime"`
	Dir       string `json:"-"` // absolute system folder
}

type Options struct {
	Folders    map[string][]string // system id -> folder names of this platform
	Extensions map[string][]string // system id -> extensions, overriding the table
	noPrograms bool
}

var (
	skipDirs  = []string{"media", "images", "videos", "downloaded_images", "downloaded_media"}
	skipExts  = []string{".txt", ".xml", ".srm", ".sav", ".part", ".mcd"}
	skipRoots = []string{"ports"} // launch scripts and their data, not ROMs
	programs  = []string{".bat", ".cmd", ".com", ".exe", ".msi", ".ps1", ".vbs", ".scr", ".lnk", ".sh"}
)

type entry struct {
	rel   string
	size  int64
	mtime int64
}

type folder struct {
	dir     string
	exts    []string // empty: every file is a game
	skip    []string
	entries []entry
	byName  map[string]int // lower-case rel -> index
	claimed map[int]bool
}

// Scan returns the games of every first level folder of the roots. When two
// roots hold the same id, the first one wins.
func Scan(roots []string, o Options) ([]Game, []string) {
	games := []Game{}
	var warnings []string
	seen := map[string]bool{}
	for _, root := range roots {
		dirs, err := os.ReadDir(root)
		if err != nil {
			warnings = append(warnings, err.Error())
			continue
		}
		linked := aliasLinks(root, dirs)
		for _, d := range dirs {
			name := d.Name()
			dir := filepath.Join(root, name)
			if linked[name] || strings.HasPrefix(name, ".") || slices.Contains(skipRoots, strings.ToLower(name)) {
				continue
			}
			if info, err := os.Stat(dir); err != nil || !info.IsDir() {
				continue
			}
			found, problems := scanFolder(dir, name, systems.Lookup(o.Folders, name), o)
			warnings = append(warnings, problems...)
			for _, g := range found {
				if !seen[g.ID] {
					seen[g.ID] = true
					games = append(games, g)
				}
			}
		}
	}
	sortGames(games)
	return games, warnings
}

func scanFolder(dir, name, id string, o Options) ([]Game, []string) {
	f := &folder{dir: dir, exts: o.Extensions[id], byName: map[string]int{}, claimed: map[int]bool{}}
	if o.noPrograms {
		f.skip = programs
	}
	if len(f.exts) == 0 {
		s, _ := systems.Get(id)
		f.exts = s.Extensions
	}
	warnings := f.read("")
	games := f.games()
	for i := range games {
		games[i].System, games[i].Folder, games[i].Dir = id, name, dir
		games[i].ID = name + "/" + games[i].ID
	}
	return games, warnings
}

func sortGames(games []Game) {
	slices.SortFunc(games, func(a, b Game) int {
		if c := strings.Compare(a.System, b.System); c != 0 {
			return c
		}
		if c := strings.Compare(SortKey(a.Title), SortKey(b.Title)); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
}

// aliasLinks finds the folders that are only a symlink to a sibling, such as
// RetroPie's genesis -> megadrive, which would list every game twice.
func aliasLinks(root string, dirs []os.DirEntry) map[string]bool {
	out := map[string]bool{}
	resolvedRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return out
	}
	for _, d := range dirs {
		if d.Type()&fs.ModeSymlink == 0 {
			continue
		}
		target, err := filepath.EvalSymlinks(filepath.Join(root, d.Name()))
		if err == nil && filepath.Dir(target) == resolvedRoot {
			out[d.Name()] = true
		}
	}
	return out
}

// SortKey files accented letters under their base letter instead of after "z".
var unaccent = strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ö", "o", "ő", "o", "ú", "u", "ü", "u", "ű", "u")

func SortKey(title string) string { return unaccent.Replace(strings.ToLower(title)) }

// read lists the files below rel. Symlinked subfolders are not followed.
func (f *folder) read(rel string) []string {
	entries, err := os.ReadDir(filepath.Join(f.dir, filepath.FromSlash(rel)))
	if err != nil {
		return []string{err.Error()}
	}
	var warnings []string
	for _, e := range entries {
		name := e.Name()
		lower := strings.ToLower(name)
		p := path.Join(rel, name)
		if strings.HasPrefix(name, ".") {
			continue
		}
		if e.IsDir() {
			if !slices.Contains(skipDirs, lower) {
				warnings = append(warnings, f.read(p)...)
			}
			continue
		}
		ext := path.Ext(lower)
		if slices.Contains(skipExts, ext) || slices.Contains(f.skip, ext) || strings.HasPrefix(ext, ".state") || isSaveSlot(ext) {
			continue
		}
		info, err := os.Stat(filepath.Join(f.dir, filepath.FromSlash(p)))
		if err != nil || !info.Mode().IsRegular() {
			if err != nil && e.Type()&fs.ModeSymlink == 0 {
				warnings = append(warnings, err.Error())
			}
			continue
		}
		f.byName[strings.ToLower(p)] = len(f.entries)
		f.entries = append(f.entries, entry{p, info.Size(), info.ModTime().Unix()})
	}
	return warnings
}

func isSaveSlot(ext string) bool {
	return len(ext) == 4 && strings.HasPrefix(ext, ".st") && ext[3] >= '0' && ext[3] <= '9'
}

func (f *folder) wanted(rel string) bool {
	return len(f.exts) == 0 || slices.Contains(f.exts, strings.ToLower(path.Ext(rel)))
}

func (f *folder) games() []Game {
	games := f.folderGames()
	// Playlists first, so the cue files they list do not show up on their own.
	for _, exts := range [][]string{{".m3u"}, {".cue", ".gdi", ".ccd"}, nil} {
		for i, e := range f.entries {
			ext := strings.ToLower(path.Ext(e.rel))
			if f.claimed[i] || !f.wanted(e.rel) || (exts != nil && !slices.Contains(exts, ext)) {
				continue
			}
			title := strings.TrimSuffix(path.Base(e.rel), path.Ext(e.rel))
			games = append(games, f.game(e.rel, title, f.group(i)))
		}
	}
	return games
}

// folderGames turns a first level subfolder into one game if it has a playlist
// or a file named after the folder.
func (f *folder) folderGames() []Game {
	var names []string
	members := map[string][]int{}
	for i, e := range f.entries {
		if dir, _, ok := strings.Cut(e.rel, "/"); ok {
			if members[dir] == nil {
				names = append(names, dir)
			}
			members[dir] = append(members[dir], i)
		}
	}
	var games []Game
	for _, dir := range names {
		main, best := -1, 0
		named := false
		for _, i := range members[dir] {
			rel := f.entries[i].rel
			if !f.wanted(rel) {
				continue
			}
			ext := strings.ToLower(path.Ext(rel))
			rank := 1
			switch ext {
			case ".m3u":
				rank, named = 3, true
			case ".cue", ".gdi", ".ccd":
				rank = 2
			}
			// "A", "B"... are alphabetical sorting folders, not games.
			if len(dir) > 1 && strings.HasPrefix(strings.ToLower(path.Base(rel)), strings.ToLower(dir)) {
				named = true
			}
			if rank > best {
				main, best = i, rank
			}
		}
		if main < 0 || !named {
			continue
		}
		for _, i := range members[dir] {
			f.claimed[i] = true
		}
		games = append(games, f.game(f.entries[main].rel, dir, members[dir]))
	}
	return games
}

// group returns the entry and everything it references, and claims them.
func (f *folder) group(i int) []int {
	f.claimed[i] = true
	out := []int{i}
	rel := f.entries[i].rel
	for _, ref := range f.references(rel) {
		p := path.Join(path.Dir(rel), ref)
		if j, ok := f.byName[strings.ToLower(p)]; ok && !f.claimed[j] {
			out = append(out, f.group(j)...)
		}
	}
	return out
}

func (f *folder) game(main, title string, members []int) Game {
	g := Game{ID: main, Title: title}
	for _, i := range members {
		e := f.entries[i]
		file := File{e.rel, e.size}
		if e.rel == main {
			g.Files = append([]File{file}, g.Files...)
		} else {
			g.Files = append(g.Files, file)
		}
		g.TotalSize += e.size
		g.MTime = max(g.MTime, e.mtime)
	}
	return g
}
