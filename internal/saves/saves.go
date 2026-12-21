// Package saves finds, serves and replaces the save files and save states of
// games. A device keeps them where its emulators expect them, a server in a
// folder of its own; both keep the replaced versions.
package saves

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"pixelbeam/internal/library"
)

const (
	MaxSize = 64 << 20
	keep    = 10
	noCore  = "_"
	romDir  = "{romDir}"
)

var (
	suffix = regexp.MustCompile(`(?i)^\.(srm|sav|rtc|dsv|mcr|mcd|eep|sra|fla|mpk|st[0-9]|state([0-9]{0,3}|\.auto)(\.png)?)$`)
	state  = regexp.MustCompile(`(?i)^\.st([0-9]|ate)`)

	ErrNoGame = errors.New("the game is not on this device")
	ErrNoCore = errors.New("save this game once on the receiving device first")
)

// File is one save file, named independently of the ROM: the emulator's folder
// and what follows the game's name.
type File struct {
	Core   string `json:"core,omitempty"`
	Suffix string `json:"suffix"`
	Size   int64  `json:"size"`
	MTime  int64  `json:"mtime"`
}

func (f File) State() bool { return state.MatchString(f.Suffix) }

// Set is the saves of one game; Version is empty for the current ones.
type Set struct {
	// Device is whose saves a server keeps, as "name~id"; empty elsewhere.
	Device  string `json:"device,omitempty"`
	System  string `json:"system"`
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
	Files   []File `json:"files"`
}

func (s Set) MTime() (t int64) {
	for _, f := range s.Files {
		t = max(t, f.MTime)
	}
	return t
}

type ref struct{ device, system, name string }

type located struct {
	File
	path    string
	wrapped bool // behind muOS's header, which is not copied
}

// Content is a save as it is copied.
type Content struct {
	io.ReadSeeker
	io.Closer
	MTime time.Time
}

func (f located) open() (Content, error) {
	file, err := os.Open(f.path)
	if err != nil {
		return Content{}, err
	}
	var r io.ReadSeeker = file
	if f.wrapped {
		r = io.NewSectionReader(file, pklHeader, f.Size)
	}
	return Content{r, file, time.Unix(f.MTime, 0)}, nil
}

type listing map[string][]os.DirEntry

func (l listing) read(dir string) []os.DirEntry {
	entries, ok := l[dir]
	if !ok {
		entries, _ = os.ReadDir(dir)
		l[dir] = entries
	}
	return entries
}

type Box struct {
	apart   bool // by device
	history string
	refs    func() []ref
	current func(ref, listing) []located
	dest    func(ref, File, []located) (string, error)
	// Set for a muOS device.
	pickles pickles
	game    func(ref) (library.Game, bool)
}

// Pickles adds the saves of muOS's own runtime, kept in dir.
func (b *Box) Pickles(dir string) { b.pickles.root = dir }

// Name is what the emulators call the saves of a game.
func Name(g library.Game) string {
	base := path.Base(g.Files[0].Path)
	return strings.TrimSuffix(base, path.Ext(base))
}

// match returns the files of dir named after the game.
func match(l listing, dir, core, name string) []located {
	var out []located
	for _, e := range l.read(dir) {
		n := e.Name()
		if e.IsDir() || len(n) <= len(name) || !strings.EqualFold(n[:len(name)], name) || !suffix.MatchString(n[len(name):]) {
			continue
		}
		p := filepath.Join(dir, n)
		info, err := os.Stat(p)
		if err != nil || !info.Mode().IsRegular() || info.Size() > MaxSize {
			continue
		}
		out = append(out, located{File: File{core, n[len(name):], info.Size(), info.ModTime().Unix()}, path: p})
	}
	return out
}

func isDir(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

// Device is the box of a machine with games. saves and states are the paths of
// the OS profile.
func Device(games []library.Game, savesDir, statesDir, history string) *Box {
	byRef := map[ref]library.Game{}
	var refs []ref
	for _, g := range games {
		r := ref{"", g.System, strings.ToLower(Name(g))}
		if _, ok := byRef[r]; !ok {
			byRef[r] = g
			refs = append(refs, ref{"", g.System, Name(g)})
		}
	}
	game := func(r ref) (library.Game, bool) {
		g, ok := byRef[ref{"", r.system, strings.ToLower(r.name)}]
		return g, ok
	}
	beside := func(g library.Game) string {
		return filepath.Join(g.Dir, filepath.FromSlash(path.Dir(g.Files[0].Path)))
	}
	b := &Box{history: history, refs: func() []ref { return refs }, game: game}
	b.current = func(r ref, l listing) []located {
		g, ok := game(r)
		if !ok {
			return nil
		}
		var out []located
		if b.pickles.root != "" {
			out = b.pickles.files(g, l)
		}
		var seen []string
		for _, root := range []string{savesDir, statesDir} {
			if root == romDir || root == "" {
				root = beside(g)
			}
			if slices.Contains(seen, root) {
				continue
			}
			seen = append(seen, root)
			// Batocera has a folder per system, muOS one per emulator core.
			if own := filepath.Join(root, g.Folder); root != beside(g) && isDir(own) {
				out = append(out, match(l, own, "", Name(g))...)
				continue
			}
			out = append(out, match(l, root, "", Name(g))...)
			if root == beside(g) {
				continue
			}
			for _, e := range l.read(root) {
				if e.IsDir() {
					out = append(out, match(l, filepath.Join(root, e.Name()), e.Name(), Name(g))...)
				}
			}
		}
		return out
	}
	// The core most games of the system are saved with.
	usual := func(system string) string {
		count := map[string]int{}
		l := listing{}
		best := ""
		for _, r := range refs {
			if r.system != system {
				continue
			}
			for _, f := range b.current(r, l) {
				if f.Core == "" || strings.HasPrefix(f.Core, pkl) {
					continue
				}
				count[f.Core]++
				if n := count[f.Core]; n > count[best] || (n == count[best] && f.Core < best) {
					best = f.Core
				}
			}
		}
		if best == "" {
			best = defaultCores[system]
		}
		return best
	}
	b.dest = func(r ref, f File, have []located) (string, error) {
		g, ok := game(r)
		if !ok {
			return "", ErrNoGame
		}
		if dest := b.pickles.dest(g, f, have); dest != "" {
			return dest, nil
		}
		// A core of muOS's runtime means nothing to RetroArch.
		if strings.HasPrefix(f.Core, pkl) {
			f.Core = ""
		}
		root := savesDir
		if f.State() {
			root = statesDir
		}
		file := Name(g) + f.Suffix
		if root == romDir || root == "" {
			return filepath.Join(beside(g), file), nil
		}
		if own := filepath.Join(root, g.Folder); isDir(own) {
			return filepath.Join(own, file), nil
		}
		// muOS makes the folder of a core only when it first writes there.
		if f.Core != "" && (isDir(filepath.Join(root, f.Core)) || isDir(filepath.Join(savesDir, f.Core))) {
			return filepath.Join(root, f.Core, file), nil
		}
		// An emulator this device already uses for the game.
		for _, h := range have {
			if h.Core != "" && !strings.HasPrefix(h.Core, pkl) {
				return filepath.Join(root, h.Core, file), nil
			}
		}
		if !hasCores(root) {
			return filepath.Join(root, g.Folder, file), nil
		}
		if core := usual(r.system); core != "" {
			return filepath.Join(root, core, file), nil
		}
		return "", ErrNoCore
	}
	return b
}

// muOS's cores, for a system with no save yet to learn from.
var defaultCores = map[string]string{
	"nes": "FCEUmm", "snes": "ChimeraSNES", "gb": "Gambatte", "gbc": "Gambatte", "gba": "gpSP", "md": "Genesis Plus GX",
	"n64": "Mupen64Plus-Next", "psx": "PCSX-ReARMed", "dreamcast": "Flycast",
}

// hasCores tells an emulator-per-folder layout from a still empty one.
func hasCores(root string) bool {
	entries, _ := os.ReadDir(root)
	return slices.ContainsFunc(entries, func(e os.DirEntry) bool { return e.IsDir() })
}

// System ids of unknown folders have a ":", which not every disk takes.
func escape(system string) string   { return strings.ReplaceAll(system, ":", "~") }
func unescape(system string) string { return strings.ReplaceAll(system, "~", ":") }

// safe rejects anything but a plain file or folder name.
func safe(s string) bool {
	return s != "" && !strings.HasPrefix(s, ".") && !strings.ContainsAny(s, "/\\\x00") &&
		strings.TrimRight(s, ". ") == s && filepath.IsLocal(s)
}

func coreDir(core string) string {
	if core == "" {
		return noCore
	}
	return core
}

// tree reads <dir>/<core>/<name><suffix>.
func tree(l listing, dir, name string) []located {
	var out []located
	for _, e := range l.read(dir) {
		if e.IsDir() {
			core := e.Name()
			if core == noCore {
				core = ""
			}
			out = append(out, match(l, filepath.Join(dir, e.Name()), core, name)...)
		}
	}
	return out
}

// Label is the device name in Set.Device.
func Label(device string) string {
	name, _, _ := strings.Cut(device, "~")
	return name
}

// Claim returns the folder of a device in a server's store. It is told apart by
// its id, and follows the device when that is renamed.
func Claim(dir, name, id string) string {
	clean := func(s string) string {
		return strings.Map(func(r rune) rune {
			if r < 0x20 || strings.ContainsRune(`/\\:*?"<>|~`, r) {
				return '_'
			}
			return r
		}, s)
	}
	name = strings.Trim(clean(name), ". ")
	if name == "" {
		name = "device"
	}
	id = clean(id)
	id = id[:min(len(id), 8)]
	device := name + "~" + id
	for _, root := range []string{dir, filepath.Join(dir, ".history")} {
		entries, _ := os.ReadDir(root)
		for _, e := range entries {
			if old, ok := strings.CutSuffix(e.Name(), "~"+id); ok && old != name && e.IsDir() {
				os.Rename(filepath.Join(root, e.Name()), filepath.Join(root, device))
			}
		}
	}
	return device
}

// Store is the box of a server, which keeps the saves of games it may not have,
// apart for every device.
func Store(dir string) *Box {
	valid := func(r ref) bool { return safe(r.device) && safe(escape(r.system)) && safe(r.name) }
	folder := func(r ref) string { return filepath.Join(dir, r.device, escape(r.system), r.name) }
	b := &Box{apart: true, history: filepath.Join(dir, ".history")}
	b.refs = func() []ref {
		var out []ref
		l := listing{}
		dirs := func(p string) (names []string) {
			for _, e := range l.read(p) {
				if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
					names = append(names, e.Name())
				}
			}
			return names
		}
		for _, d := range dirs(dir) {
			for _, s := range dirs(filepath.Join(dir, d)) {
				for _, n := range dirs(filepath.Join(dir, d, s)) {
					out = append(out, ref{d, unescape(s), n})
				}
			}
		}
		return out
	}
	b.current = func(r ref, l listing) []located {
		if !valid(r) {
			return nil
		}
		return tree(l, folder(r), r.name)
	}
	b.dest = func(r ref, f File, _ []located) (string, error) {
		if !valid(r) {
			return "", fmt.Errorf("unsafe name: %q", r.name)
		}
		return filepath.Join(folder(r), coreDir(f.Core), r.name+f.Suffix), nil
	}
	return b
}

func (b *Box) versions(r ref) string {
	return filepath.Join(b.history, r.device, escape(r.system), r.name)
}

func files(in []located) []File {
	out := make([]File, len(in))
	for i, f := range in {
		out[i] = f.File
	}
	return out
}

// List returns the current saves of every game, then the older versions of it,
// newest first.
func (b *Box) List() []Set {
	out := []Set{}
	l := listing{}
	for _, r := range b.refs() {
		if now := b.current(r, l); len(now) > 0 {
			out = append(out, Set{r.device, r.system, r.name, "", files(now)})
		}
		if !safe(r.name) {
			continue
		}
		old := l.read(b.versions(r))
		for i := len(old) - 1; i >= 0; i-- {
			if v := tree(l, filepath.Join(b.versions(r), old[i].Name()), r.name); len(v) > 0 {
				out = append(out, Set{r.device, r.system, r.name, old[i].Name(), files(v)})
			}
		}
	}
	return out
}

// Has tells whether there are saves of a game already.
func (b *Box) Has(system, name string) bool {
	return len(b.current(ref{"", system, name}, listing{})) > 0
}

// Open returns the path of a listed file. Nothing of the request is used to
// build a path unless it names something that exists.
func (b *Box) Open(s Set, core, sfx string) (Content, bool) {
	r := ref{s.Device, s.System, s.Name}
	var list []located
	switch {
	case s.Version == "":
		list = b.current(r, listing{})
	case (s.Device == "" || safe(s.Device)) && safe(escape(s.System)) && safe(s.Name) && safe(s.Version):
		list = tree(listing{}, filepath.Join(b.versions(r), s.Version), s.Name)
	}
	for _, f := range list {
		if f.Core == core && f.Suffix == sfx {
			c, err := f.open()
			return c, err == nil
		}
	}
	return Content{}, false
}

type incoming struct {
	File
	dest, part string
}

// Put replaces the saves of a game with those of s, after keeping the current
// ones as a version. It reports false if they were the same already.
func (b *Box) Put(s Set, fetch func(File) (io.ReadCloser, error)) (changed bool, err error) {
	r := ref{s.Device, s.System, s.Name}
	// What a device takes from a server is its own from then on.
	if !b.apart {
		r.device = ""
	}
	have := b.current(r, listing{})
	var in []incoming
	var made []string
	seen := map[string]bool{}
	defer func() {
		for _, f := range in {
			os.Remove(f.part)
		}
		// A failed copy leaves no empty folders behind.
		for _, dir := range slices.Backward(made) {
			os.Remove(dir)
		}
	}()
	// Two emulators of the sender may map to one file here: the newer wins.
	list := slices.Clone(s.Files)
	slices.SortStableFunc(list, func(x, y File) int { return int(y.MTime - x.MTime) })
	for _, f := range list {
		if !suffix.MatchString(f.Suffix) || (f.Core != "" && (!safe(f.Core) || f.Core == noCore)) || f.Size < 0 || f.Size > MaxSize {
			return false, fmt.Errorf("bad data from the other device: %q", f.Suffix)
		}
		dest, err := b.dest(r, f, have)
		if err != nil {
			return false, err
		}
		if seen[dest] {
			continue
		}
		seen[dest] = true
		if b.unchanged(have, dest, f) {
			continue
		}
		var missing []string
		for d := filepath.Dir(dest); !isDir(d) && d != filepath.Dir(d); d = filepath.Dir(d) {
			missing = append(missing, d)
		}
		slices.Reverse(missing)
		made = append(made, missing...)
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return false, err
		}
		in = append(in, incoming{f, dest, dest + ".part"})
		if err := download(dest+".part", f, fetch); err != nil {
			return false, err
		}
		if b.pickles.isState(dest) {
			if err := wrap(dest + ".part"); err != nil {
				return false, err
			}
		}
	}
	in = slices.DeleteFunc(in, func(f incoming) bool {
		if !same(f.part, f.dest) {
			return false
		}
		os.Remove(f.part)
		return true
	})
	if len(in) == 0 {
		return false, nil
	}
	if err := b.snapshot(r, have); err != nil {
		return false, fmt.Errorf("cannot back up the old save: %w", err)
	}
	for _, f := range in {
		if err := os.Rename(f.part, f.dest); err != nil {
			return true, err
		}
		if f.MTime > 0 {
			t := time.Unix(f.MTime, 0)
			os.Chtimes(f.dest, t, t)
		}
		if b.pickles.isState(f.dest) {
			g, _ := b.game(r)
			if err := b.pickles.list(g, f.dest, f.MTime); err != nil {
				return true, err
			}
		}
	}
	return true, nil
}

// unchanged spares a server copying a file that has arrived before. A device
// compares the contents instead, as what it replaces may differ only in them.
func (b *Box) unchanged(have []located, dest string, f File) bool {
	return b.apart && f.MTime > 0 && slices.ContainsFunc(have, func(h located) bool {
		return h.path == dest && h.Size == f.Size && h.MTime == f.MTime
	})
}

// Wanted returns the indexes of the files of s that Put would fetch, in the
// order it asks for them.
func (b *Box) Wanted(s Set) []int {
	r := ref{s.Device, s.System, s.Name}
	if !b.apart {
		r.device = ""
	}
	have := b.current(r, listing{})
	order := make([]int, len(s.Files))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(x, y int) int { return int(s.Files[y].MTime - s.Files[x].MTime) })
	seen := map[string]bool{}
	out := []int{}
	for _, i := range order {
		f := s.Files[i]
		// What cannot be placed is asked for, so that Put reports why.
		dest, err := b.dest(r, f, have)
		if err == nil {
			if seen[dest] {
				continue
			}
			seen[dest] = true
			if b.unchanged(have, dest, f) {
				continue
			}
		}
		out = append(out, i)
	}
	return out
}

func download(dest string, f File, fetch func(File) (io.ReadCloser, error)) error {
	src, err := fetch(f)
	if err != nil {
		return err
	}
	defer src.Close()
	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(src, f.Size+1))
	if err == nil {
		// Handhelds are switched off without warning.
		err = out.Sync()
	}
	if e := out.Close(); err == nil {
		err = e
	}
	if err == nil && n != f.Size {
		err = errors.New("the save changed while it was copied")
	}
	return err
}

func same(a, b string) bool {
	x, err := os.ReadFile(a)
	if err != nil {
		return false
	}
	y, err := os.ReadFile(b)
	return err == nil && bytes.Equal(x, y)
}

func (b *Box) snapshot(r ref, have []located) error {
	if len(have) == 0 {
		return nil
	}
	root := b.versions(r)
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	stamp := time.Now().Format("20060102-150405")
	version := filepath.Join(root, stamp)
	for n := 2; ; n++ {
		err := os.Mkdir(version, 0o755)
		if err == nil {
			break
		}
		if !errors.Is(err, os.ErrExist) {
			return err
		}
		version = filepath.Join(root, fmt.Sprintf("%s-%02d", stamp, n))
	}
	for _, f := range have {
		content, err := f.open()
		if err != nil {
			return err
		}
		data, err := io.ReadAll(content)
		content.Close()
		if err != nil {
			return err
		}
		dest := filepath.Join(version, coreDir(f.Core), r.name+f.Suffix)
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dest, data, 0o644); err != nil {
			return err
		}
		t := time.Unix(f.MTime, 0)
		os.Chtimes(dest, t, t)
	}
	old, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	for i := 0; i < len(old)-keep; i++ {
		os.RemoveAll(filepath.Join(root, old[i].Name()))
	}
	return nil
}
