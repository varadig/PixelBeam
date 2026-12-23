package library

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCreateFolders(t *testing.T) {
	root := t.TempDir()
	platform := map[string][]string{"md": {"megadrive", "genesis"}}
	if err := CreateFolders(root, platform); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"nes", "snes", "megadrive", "psx", "dos"} {
		if info, err := os.Stat(filepath.Join(root, name)); err != nil || !info.IsDir() {
			t.Fatal("missing", name)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "genesis")); err == nil {
		t.Fatal("two folders for one system")
	}

	// What the user removed stays removed, and a file in the way is no folder.
	os.Remove(filepath.Join(root, "psx"))
	if err := CreateFolders(root, platform); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "psx")); err == nil {
		t.Fatal("came back")
	}

	arranged := t.TempDir()
	os.Mkdir(filepath.Join(arranged, "Games"), 0o755)
	if err := CreateFolders(arranged, platform); err != nil {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(arranged); len(entries) != 1 {
		t.Fatal("touched an arranged root:", len(entries))
	}

	files := t.TempDir()
	os.WriteFile(filepath.Join(files, "readme.txt"), nil, 0o644)
	if err := CreateFolders(files, platform); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(files, "nes")); err != nil {
		t.Fatal("a file made it count as arranged")
	}
}

func TestAddFolders(t *testing.T) {
	root := t.TempDir()
	platform := map[string][]string{"md": {"megadrive", "genesis"}}
	os.Mkdir(filepath.Join(root, "Genesis"), 0o755)
	os.Mkdir(filepath.Join(root, "SNES"), 0o755)
	os.Mkdir(filepath.Join(root, "my own"), 0o755)
	n, err := AddFolders(root, platform)
	if err != nil || n < 30 {
		t.Fatal(n, err)
	}
	// The file system may ignore case: count the names, do not look them up.
	count := map[string]int{}
	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		count[strings.ToLower(e.Name())]++
	}
	if count["megadrive"] != 0 || count["genesis"] != 1 || count["snes"] != 1 {
		t.Fatal("a second folder for a system:", count)
	}
	if _, err := os.Stat(filepath.Join(root, "psx")); err != nil {
		t.Fatal("psx was not made")
	}
	if again, err := AddFolders(root, platform); err != nil || again != 0 {
		t.Fatal("not idempotent:", again, err)
	}
}
