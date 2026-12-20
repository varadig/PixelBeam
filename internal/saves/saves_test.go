package saves

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pixelbeam/internal/library"
)

func write(t *testing.T, p, data string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func fetch(data string) func(File) (io.ReadCloser, error) {
	return func(File) (io.ReadCloser, error) { return io.NopCloser(strings.NewReader(data)), nil }
}

// muOS keeps a folder per emulator core.
func TestCoreFolders(t *testing.T) {
	base := t.TempDir()
	files, states := filepath.Join(base, "file"), filepath.Join(base, "state")
	games := []library.Game{{System: "gba", Folder: "GBA", Dir: filepath.Join(base, "GBA"), Files: []library.File{{Path: "Zelda.gba"}}}}
	write(t, filepath.Join(files, "mGBA", "Zelda.srm"), "a")
	write(t, filepath.Join(states, "gpSP", "Zelda.state.png"), "b")
	write(t, filepath.Join(states, "gpSP", "Zelda 2.state"), "other game")
	box := Device(games, files, states, filepath.Join(base, "history"))

	list := box.List()
	if len(list) != 1 || len(list[0].Files) != 2 || list[0].Files[0].Core != "mGBA" {
		t.Fatal(list)
	}
	// A save without a core, as from RetroPie, joins the emulator in use.
	set := Set{System: "gba", Name: "zelda", Files: []File{{Suffix: ".srm", Size: 3}}}
	if changed, err := box.Put(set, fetch("new")); err != nil || !changed {
		t.Fatal(changed, err)
	}
	if data, _ := os.ReadFile(filepath.Join(files, "mGBA", "Zelda.srm")); string(data) != "new" {
		t.Fatal(string(data))
	}
	if list = box.List(); len(list) != 2 || list[1].Version == "" {
		t.Fatal("no version", list)
	}

	// The core is known by its save folder, though it has no state yet.
	write(t, filepath.Join(files, "Flycast", "x"), "x")
	sonic := Set{System: "gba", Name: "zelda", Files: []File{{Core: "Flycast", Suffix: ".state", Size: 1}}}
	if _, err := box.Put(sonic, fetch("s")); err != nil {
		t.Fatal(err)
	}

	// Nothing tells which core a game never saved here would use.
	games[0] = library.Game{System: "pce", Folder: "PCE", Dir: games[0].Dir, Files: []library.File{{Path: "Metroid.pce"}}}
	box = Device(games, files, states, filepath.Join(base, "history"))
	set.System, set.Name = "pce", "Metroid"
	if _, err := box.Put(set, fetch("new")); err != ErrNoCore {
		t.Fatal(err)
	}
}

// A game never saved goes where the others of its system are.
func TestUsualCore(t *testing.T) {
	base := t.TempDir()
	files := filepath.Join(base, "file")
	game := func(name string) library.Game {
		return library.Game{System: "gba", Folder: "GBA", Dir: base, Files: []library.File{{Path: name + ".gba"}}}
	}
	write(t, filepath.Join(files, "mGBA", "Old.srm"), "a")
	box := Device([]library.Game{game("Old"), game("New")}, files, files, filepath.Join(base, "history"))
	if box.Has("gba", "New") || !box.Has("gba", "old") {
		t.Fatal("Has")
	}
	if _, err := box.Put(Set{System: "gba", Name: "New", Files: []File{{Suffix: ".srm", Size: 1}}}, fetch("n")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(files, "mGBA", "New.srm")); err != nil {
		t.Fatal(err)
	}
}

func TestUnsafe(t *testing.T) {
	dir := t.TempDir()
	box := Store(dir)
	for _, s := range []Set{
		{Device: "..", System: "gb", Name: "a", Files: []File{{Suffix: ".srm", Size: 1}}},
		{Device: "d", System: "gb", Name: "../a", Files: []File{{Suffix: ".srm", Size: 1}}},
		{Device: "d", System: "gb", Name: "a", Files: []File{{Suffix: ".exe", Size: 1}}},
		{Device: "d", System: "gb", Name: "a", Files: []File{{Core: "..", Suffix: ".srm", Size: 1}}},
		{Device: "d", System: "gb", Name: "a", Files: []File{{Suffix: ".srm", Size: 5}}},
	} {
		if _, err := box.Put(s, fetch("x")); err == nil {
			t.Fatal("accepted", s)
		}
	}
	if len(box.List()) != 0 {
		t.Fatal(box.List())
	}
	if first := Claim(dir, "Old", "abc"); first != "Old~abc" {
		t.Fatal(first)
	}
	write(t, filepath.Join(dir, "Old~abc", "gb", "a", "_", "a.srm"), "x")
	Claim(dir, "New", "abc")
	if got := box.List(); len(got) != 1 || Label(got[0].Device) != "New" {
		t.Fatal("not renamed", got)
	}
}
