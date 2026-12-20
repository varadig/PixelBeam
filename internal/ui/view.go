package ui

import (
	"cmp"
	"path"
	"slices"
	"strings"
	"time"

	"pixelbeam/internal/core"
	"pixelbeam/internal/library"
	"pixelbeam/internal/ui/gfx"
	"pixelbeam/internal/ui/input"
)

const (
	byName = iota
	bySize
	byExt
	sortKeys
)

var sortNames = [sortKeys]string{"byName", "bySize", "byExt"}

// sortOrder is kept while the app runs, the filters only while the folder is open.
type sortOrder struct {
	by   int
	desc bool
}

var sizeRanges = []struct {
	label    string
	min, max int64 // max 0: no limit
}{
	{"", 0, 0},
	{"< 1 MB", 0, 1 << 20},
	{"1–16 MB", 1 << 20, 16 << 20},
	{"16–128 MB", 16 << 20, 128 << 20},
	{"128 MB – 1 GB", 128 << 20, 1 << 30},
	{"> 1 GB", 1 << 30, 0},
}

type filter struct {
	name string
	ext  string // lower case with the dot
	size int    // index into sizeRanges
}

// ext is the extension of the main file.
func ext(g library.Game) string { return strings.ToLower(path.Ext(g.Files[0].Path)) }

func (f filter) match(g library.Game) bool {
	r := sizeRanges[f.size]
	return (f.ext == "" || ext(g) == f.ext) &&
		g.TotalSize >= r.min && (r.max == 0 || g.TotalSize < r.max) &&
		(f.name == "" || strings.Contains(library.SortKey(g.Title), library.SortKey(f.name)))
}

// visibleKey tells when the cached list is stale.
type visibleKey struct {
	order   sortOrder
	filter  filter
	missing bool
	owned   int
}

// entry is one row: a subfolder with everything below it, or a game.
type entry struct {
	up     bool   // "..", back to the parent
	folder string // path in the system folder, "" for a game
	games  []library.Game
	game   library.Game
}

// folderOf is the subfolder a game shows up in. A game made of a whole folder,
// named after it, counts as lying in the system folder.
func folderOf(g library.Game) string {
	dir := path.Dir(g.Files[0].Path)
	first, _, _ := strings.Cut(dir, "/")
	if dir == "." || first == g.Title {
		return ""
	}
	return dir
}

// group puts the subfolders first. A search by name lists the games flat.
func group(games []library.Game, dir string, flat bool) []entry {
	var out, direct []entry
	at := map[string]int{}
	for _, g := range games {
		sub := strings.TrimPrefix(folderOf(g), dir)
		sub = strings.TrimPrefix(sub, "/")
		if flat || sub == "" {
			direct = append(direct, entry{game: g})
			continue
		}
		name, _, _ := strings.Cut(sub, "/")
		full := path.Join(dir, name)
		i, ok := at[full]
		if !ok {
			i = len(out)
			at[full] = i
			out = append(out, entry{folder: full})
		}
		out[i].games = append(out[i].games, g)
	}
	slices.SortFunc(out, func(x, y entry) int { return strings.Compare(library.SortKey(x.folder), library.SortKey(y.folder)) })
	return append(out, direct...)
}

// visible returns the filtered and sorted games below the shown folder, and
// refreshes the rows. It is cached: it runs every frame and an arcade folder
// holds thousands.
func (s *gamesScreen) visible(owned map[string]bool, order sortOrder) []library.Game {
	key := visibleKey{order, s.filter, s.missing, 0}
	if s.missing {
		key.owned = len(owned)
	}
	if s.cached && key == s.key {
		return s.shown
	}
	type item struct {
		g         library.Game
		name, ext string
	}
	var items []item
	for _, g := range s.system.games {
		below := s.dir == "" || folderOf(g) == s.dir || strings.HasPrefix(folderOf(g), s.dir+"/")
		if below && s.filter.match(g) && !(s.missing && owned[core.Key(g)]) {
			items = append(items, item{g, library.SortKey(g.Title), ext(g)})
		}
	}
	slices.SortStableFunc(items, func(x, y item) int {
		c := 0
		switch order.by {
		case bySize:
			c = cmp.Compare(x.g.TotalSize, y.g.TotalSize)
		case byExt:
			c = strings.Compare(x.ext, y.ext)
		}
		if c == 0 {
			c = strings.Compare(x.name, y.name)
		}
		if order.desc {
			return -c
		}
		return c
	})
	s.shown = make([]library.Game, len(items))
	for i, it := range items {
		s.shown[i] = it.g
	}
	s.entries = append([]entry{{up: true}}, group(s.shown, s.dir, s.filter.name != "")...)
	// A new list starts on its first item, not on "..".
	if s.list.sel == 0 && len(s.entries) > 1 {
		s.list.sel = 1
	}
	s.key, s.cached = key, true
	return s.shown
}

// ---- sort and filter

type viewScreen struct {
	list  list
	games *gamesScreen
}

var viewItems = []string{"sortBy", "sortDir", "nameFilter", "extFilter", "sizeFilter", "missingFilter", "clearFilters"}

func (s *viewScreen) header(a *App) string { return a.tr("view") }

func (s *viewScreen) footer(a *App) string { return a.hints("hSelect", "hBack") }

func (s *viewScreen) items() *list { return &s.list }

func (s *viewScreen) extensions() []string {
	out := []string{""}
	for _, g := range s.games.system.games {
		out = append(out, ext(g))
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func (s *viewScreen) press(a *App, b input.Button) {
	s.list.press(b, len(viewItems), pageRows, a.now)
	step := 1
	switch b {
	case input.B, input.Y:
		a.pop()
		return
	case input.Left:
		step = -1
	case input.A, input.Right:
	default:
		return
	}
	g := s.games
	turn := func(i, n int) int { return (i + step + n) % n }
	switch viewItems[s.list.sel] {
	case "sortBy":
		a.order.by = turn(a.order.by, sortKeys)
	case "sortDir":
		a.order.desc = !a.order.desc
	case "nameFilter":
		if b != input.A {
			return
		}
		a.push(newEditor(a.tr("nameFilter"), nameAlphabet, g.filter.name, func(v string) {
			g.filter.name = v
			g.list = list{moved: a.now}
		}))
		return
	case "extFilter":
		all := s.extensions()
		g.filter.ext = all[turn(max(0, slices.Index(all, g.filter.ext)), len(all))]
	case "sizeFilter":
		g.filter.size = turn(g.filter.size, len(sizeRanges))
	case "missingFilter":
		g.missing = !g.missing
	case "clearFilters":
		if b != input.A {
			return
		}
		g.filter, g.missing = filter{}, false
	}
	g.list = list{moved: a.now}
}

func (s *viewScreen) draw(a *App, c gfx.Canvas, now time.Time) bool {
	g := s.games
	return s.list.draw(c, bodyTop, a.body, len(viewItems), func(i int) row {
		r := row{text: a.tr(viewItems[i])}
		switch viewItems[i] {
		case "sortBy":
			r.right = a.tr(sortNames[a.order.by])
		case "sortDir":
			r.right = a.tr("ascending")
			if a.order.desc {
				r.right = a.tr("descending")
			}
		case "nameFilter":
			r.right = cmp.Or(g.filter.name, "–")
		case "extFilter":
			r.right = cmp.Or(g.filter.ext, a.tr("any"))
		case "sizeFilter":
			r.right = cmp.Or(sizeRanges[g.filter.size].label, a.tr("any"))
		case "missingFilter":
			r.right = a.tr("off")
			if g.missing {
				r.right = a.tr("on")
			}
		}
		return r
	}, now)
}
