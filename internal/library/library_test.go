package library

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func tree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func summary(games []Game) []string {
	var out []string
	for _, g := range games {
		var files []string
		for _, f := range g.Files {
			files = append(files, f.Path)
		}
		out = append(out, g.System+"|"+g.ID+"|"+g.Title+"|"+strings.Join(files, ","))
	}
	return out
}

func check(t *testing.T, root string, o Options, want ...string) {
	t.Helper()
	games, warnings := Scan([]string{root}, o)
	if len(warnings) > 0 {
		t.Error(warnings)
	}
	if got := summary(games); !slices.Equal(got, want) {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestMultiFileGames(t *testing.T) {
	root := tree(t, map[string]string{
		"psx/a.cue":              "\ufeffFILE \"A.BIN\" BINARY\r\n",
		"psx/a.bin":              "1",
		"psx/two.m3u":            "# discs\nd1.cue\nd2.chd\n",
		"psx/d1.cue":             "FILE d1.bin BINARY\n",
		"psx/d1.bin":             "1",
		"psx/d2.chd":             "1",
		"psx/c.ccd":              "",
		"psx/c.img":              "1",
		"psx/c.sub":              "1",
		"psx/evil.cue":           "FILE \"../secret.bin\" BINARY\n",
		"secret.bin":             "1",
		"dreamcast/g.gdi":        "2\n1 0 4 2352 track01.bin 0\n2 600 0 2352 \"track 02.raw\" 0\n",
		"dreamcast/track01.bin":  "1",
		"dreamcast/track 02.raw": "1",
	})
	check(t, root, Options{},
		"dreamcast|dreamcast/g.gdi|g|g.gdi,track01.bin,track 02.raw",
		"psx|psx/a.cue|a|a.cue,a.bin",
		"psx|psx/c.ccd|c|c.ccd,c.img,c.sub",
		"psx|psx/evil.cue|evil|evil.cue",
		"psx|psx/two.m3u|two|two.m3u,d1.cue,d1.bin,d2.chd",
	)
}

func TestSubfolders(t *testing.T) {
	root := tree(t, map[string]string{
		"psx/Final Fantasy VII/Final Fantasy VII (Disc 1).cue": `FILE "ff1.bin" BINARY`,
		"psx/Final Fantasy VII/ff1.bin":                        "1",
		"psx/Final Fantasy VII/notes.pdf":                      "1",
		"snes/hacks/One.sfc":                                   "1",
		"snes/hacks/Two.sfc":                                   "1",
	})
	check(t, root, Options{},
		"psx|psx/Final Fantasy VII/Final Fantasy VII (Disc 1).cue|Final Fantasy VII|"+
			"Final Fantasy VII/Final Fantasy VII (Disc 1).cue,Final Fantasy VII/ff1.bin,Final Fantasy VII/notes.pdf",
		"snes|snes/hacks/One.sfc|One|hacks/One.sfc",
		"snes|snes/hacks/Two.sfc|Two|hacks/Two.sfc",
	)
}

func TestSkippedAndAccented(t *testing.T) {
	root := tree(t, map[string]string{
		"nes/Árvíztűrő tükörfúrógép.NES": "1",
		"nes/.hidden.nes":                "1",
		"nes/gamelist.xml":               "1",
		"nes/readme.txt":                 "1",
		"nes/x.srm":                      "1",
		"nes/x.state3":                   "1",
		"nes/x.st0":                      "1",
		"nes/x.nes.part":                 "1",
		"nes/SETUP.EXE":                  "1",
		"nes/images/x.nes":               "1",
		"ports/run.sh":                   "1",
		"Homebrew/game.xyz":              "1",
	})
	check(t, root, Options{},
		"nes|nes/Árvíztűrő tükörfúrógép.NES|Árvíztűrő tükörfúrógép|Árvíztűrő tükörfúrógép.NES",
		"unknown:Homebrew|Homebrew/game.xyz|game|game.xyz",
	)
}

func TestPlatformOptionsAndDuplicates(t *testing.T) {
	a := tree(t, map[string]string{"gba/x.gba": "1", "gba/y.custom": "1"})
	b := tree(t, map[string]string{"gba/x.gba": "22"})
	games, _ := Scan([]string{a, b}, Options{Extensions: map[string][]string{"gba": {".gba", ".custom"}}})
	if len(games) != 2 || games[0].TotalSize != 1 {
		t.Errorf("%v", summary(games))
	}
}

func TestAliasSymlinkListedOnce(t *testing.T) {
	root := tree(t, map[string]string{"megadrive/x.md": "1"})
	if err := os.Symlink(filepath.Join(root, "megadrive"), filepath.Join(root, "genesis")); err != nil {
		t.Skip("cannot create symlinks:", err)
	}
	check(t, root, Options{}, "md|megadrive/x.md|x|x.md")
}

func TestAccentedTitlesSortUnderBaseLetter(t *testing.T) {
	root := tree(t, map[string]string{"nes/Zeta.nes": "1", "nes/Árnyék.nes": "1", "nes/Beta.nes": "1"})
	check(t, root, Options{},
		"nes|nes/Árnyék.nes|Árnyék|Árnyék.nes", "nes|nes/Beta.nes|Beta|Beta.nes", "nes|nes/Zeta.nes|Zeta|Zeta.nes")
}
