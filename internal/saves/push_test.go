package saves

import (
	"errors"
	"io"
	"os"
	"strings"
	"testing"
)

func TestStorePut(t *testing.T) {
	dir := t.TempDir()
	b := Store(dir)
	s := Set{Device: "a~1", System: "gba", Name: "Game", Files: []File{{Core: "gpSP", Suffix: ".srm", Size: 4, MTime: 1000}}}
	broken := func(File) (io.ReadCloser, error) { return nil, errors.New("unreachable") }
	if _, err := b.Put(s, broken); err == nil {
		t.Fatal("no error")
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Fatal("folders left behind", left)
	}
	if got := b.Wanted(s); len(got) != 1 {
		t.Fatal(got)
	}
	if _, err := b.Put(s, func(File) (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("save")), nil }); err != nil {
		t.Fatal(err)
	}
	if got := b.Wanted(s); len(got) != 0 {
		t.Fatal("wanted again", got)
	}
	if changed, err := b.Put(s, broken); changed || err != nil {
		t.Fatal(changed, err)
	}
}
