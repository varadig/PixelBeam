package library

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestScanShares(t *testing.T) {
	top := t.TempDir()
	for _, f := range []string{
		"root/snes/One.sfc", "root/CV/secret.zip", "root/notes.zip",
		"Full Set/A/Aladdin.md", "Full Set/A/Asterix.md", "Full Set/A/readme.exe",
		"NES/Two.nes",
	} {
		p := filepath.Join(top, filepath.FromSlash(f))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	games, reports, _ := ScanShares([]Share{
		{Path: filepath.Join(top, "root")},
		{Path: filepath.Join(top, "Full Set"), System: "md"},
		{Path: filepath.Join(top, "NES")},
		{Path: filepath.Join(top, "gone")},
	}, Options{})

	var got []string
	for _, g := range games {
		got = append(got, g.System+":"+g.ID)
	}
	want := []string{"md:Full Set/A/Aladdin.md", "md:Full Set/A/Asterix.md", "nes:NES/Two.nes", "snes:snes/One.sfc"}
	if !slices.Equal(got, want) {
		t.Errorf("games = %q, want %q", got, want)
	}
	if !slices.Equal(reports[0].Skipped, []string{"CV"}) || reports[1].Games != 2 || !reports[3].Missing {
		t.Errorf("reports = %+v", reports)
	}
}

func TestSharesLeaveProgramsOut(t *testing.T) {
	root := tree(t, map[string]string{"dos/a.zip": "1", "dos/run.BAT": "1", "dos/setup.exe": "1"})
	games, _, _ := ScanShares([]Share{{Path: root}}, Options{})
	if len(games) != 1 || games[0].Title != "a" {
		t.Errorf("%v", summary(games))
	}
}
