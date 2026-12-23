package netplay

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// The test program plays RetroArch: NETPLAY_FAKE says where it writes its log.
func TestMain(m *testing.M) {
	if mode := os.Getenv("NETPLAY_FAKE"); mode != "" {
		fakeRetroArch(mode)
	}
	os.Exit(m.Run())
}

func fakeRetroArch(mode string) {
	var cfg string
	for _, a := range os.Args[1:] {
		if v, ok := strings.CutPrefix(a, "--appendconfig="); ok {
			cfg = v
		}
	}
	const line = "[INFO] [Netplay] You have joined as player 2\n"
	switch mode {
	case "file":
		os.WriteFile(filepath.Join(filepath.Dir(cfg), "retroarch.log"), []byte(line), 0o644)
	case "stderr":
		fmt.Fprint(os.Stderr, line)
	case "args":
		fmt.Println(strings.Join(os.Args[1:], "|"))
	}
	os.Exit(0)
}

func nativeRuntime(t *testing.T) *Runtime {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "fceumm"+coreName+".dll"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	return &Runtime{Cores: filepath.Join(dir, "*"+coreName+".dll"), Ext: ".dll", Exe: os.Args[0]}
}

func TestRunNative(t *testing.T) {
	r := nativeRuntime(t)
	if got := r.Installed(); len(got) != 1 || got[0] != "fceumm" {
		t.Fatal(got)
	}
	for mode, want := range map[string]Outcome{
		"file":   {Seen: true, Joined: true},
		"stderr": {Seen: true, Joined: true},
		"silent": {},
	} {
		t.Setenv("NETPLAY_FAKE", mode)
		out, err := r.Run(Session{Host: "10.0.0.2", Core: "fceumm", ROM: "game.nes", Name: "Pi"}, nil)
		if err != nil || out != want {
			t.Fatal(mode, out, err)
		}
	}

	t.Setenv("NETPLAY_FAKE", "args")
	var log bytes.Buffer
	if _, err := r.Run(Session{Core: "fceumm", ROM: "C:/roms/game.nes", Name: "Pi"}, &log); err != nil {
		t.Fatal(err)
	}
	args := strings.Split(strings.TrimSpace(log.String()), "|")
	if len(args) < 9 || args[0] != "-v" || args[1] != "-L" || !strings.HasSuffix(args[2], "fceumm"+coreName+".dll") ||
		args[3] != "-H" || args[len(args)-1] != "C:/roms/game.nes" || !strings.HasPrefix(args[len(args)-2], "--appendconfig=") {
		t.Fatal(args)
	}

	if _, err := (&Runtime{Cores: r.Cores, Ext: ".dll"}).Run(Session{Core: "fceumm"}, nil); err == nil {
		t.Fatal("started without a program")
	}
}

func TestFindWindows(t *testing.T) {
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", filepath.Join(home, "none"))
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "none"))
	t.Setenv("ProgramFiles", filepath.Join(home, "none"))
	t.Setenv("ProgramFiles(x86)", filepath.Join(home, "none"))
	t.Setenv("SystemDrive", filepath.Join(home, "none"))
	t.Setenv("PATH", "")

	if findWindows("") != nil {
		t.Fatal("found nothing, yet")
	}
	dir := filepath.Join(home, "RetroArch-Win64")
	os.MkdirAll(filepath.Join(dir, "cores"), 0o755)
	if findWindows("") != nil {
		t.Fatal("no program in it")
	}
	os.WriteFile(filepath.Join(dir, "retroarch.exe"), nil, 0o644)
	r := findWindows("")
	if r == nil || r.Exe != filepath.Join(dir, "retroarch.exe") || r.Ext != ".dll" {
		t.Fatal(r)
	}
	// The config names it, as a folder or as the program.
	other := filepath.Join(home, "elsewhere")
	os.MkdirAll(filepath.Join(other, "cores"), 0o755)
	os.WriteFile(filepath.Join(other, "retroarch.exe"), nil, 0o644)
	for _, hint := range []string{other, filepath.Join(other, "retroarch.exe")} {
		if r := findWindows(hint); r == nil || filepath.Dir(r.Exe) != other {
			t.Fatal(hint, r)
		}
	}
}

func TestFindUnix(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no execute bits")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", "")
	t.Setenv("PATH", filepath.Join(home, "bin"))
	cores := filepath.Join(home, ".config", "retroarch", "cores")
	os.MkdirAll(cores, 0o755)
	os.WriteFile(filepath.Join(cores, "picodrive_libretro.so"), nil, 0o644)

	custom := filepath.Join(home, "RetroArch")
	os.MkdirAll(filepath.Join(custom, "cores"), 0o755)
	os.WriteFile(filepath.Join(custom, "retroarch"), nil, 0o755)
	os.WriteFile(filepath.Join(custom, "cores", "snes9x2010_libretro.so"), nil, 0o644)
	// A folder or the program, from the config, comes first and brings its cores.
	for _, hint := range []string{custom, filepath.Join(custom, "retroarch")} {
		r := findUnix(hint)
		if r == nil || r.Exe != filepath.Join(custom, "retroarch") {
			t.Fatal(hint, r)
		}
		if got := r.Installed(); !slices.Equal(got, []string{"picodrive", "snes9x2010"}) {
			t.Fatal(hint, got)
		}
	}
	// A file that cannot be run is no RetroArch.
	os.Chmod(filepath.Join(custom, "retroarch"), 0o644)
	if r := findUnix(custom); r != nil && r.Exe == filepath.Join(custom, "retroarch") {
		t.Fatal("not executable")
	}
}
