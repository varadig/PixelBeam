package ui

import (
	"slices"
	"testing"

	"pixelbeam/internal/library"
)

func TestSortAndFilter(t *testing.T) {
	game := func(title, file string, size int64) library.Game {
		return library.Game{Title: title, Files: []library.File{{Path: file}}, TotalSize: size}
	}
	s := &gamesScreen{system: systemCount{games: []library.Game{
		game("Árnyék", "a.ZIP", 2<<20), game("Beta", "b.sfc", 100), game("Zeta", "z.sfc", 3<<20),
	}}}
	check := func(o sortOrder, f filter, want ...string) {
		t.Helper()
		s.filter = f
		var got []string
		for _, g := range s.visible(nil, o) {
			got = append(got, g.Title)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%+v %+v: got %v, want %v", o, f, got, want)
		}
	}
	check(sortOrder{}, filter{}, "Árnyék", "Beta", "Zeta")
	check(sortOrder{by: bySize}, filter{}, "Beta", "Árnyék", "Zeta")
	check(sortOrder{by: bySize, desc: true}, filter{}, "Zeta", "Árnyék", "Beta")
	check(sortOrder{by: byExt}, filter{}, "Beta", "Zeta", "Árnyék")
	check(sortOrder{}, filter{ext: ".zip"}, "Árnyék")
	check(sortOrder{}, filter{size: 1}, "Beta")
	check(sortOrder{}, filter{name: "arny"}, "Árnyék")
}
