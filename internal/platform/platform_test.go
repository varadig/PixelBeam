package platform

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"pixelbeam/internal/config"
	"pixelbeam/internal/detect"
	"pixelbeam/internal/profiles"
)

const factsDir = "../../testdata/facts"

func load(t *testing.T, path string, v any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		t.Fatal(err)
	}
}

func resolve(t *testing.T, set *profiles.Set, f *detect.Facts) *Platform {
	t.Helper()
	p, err := Resolve(Options{Set: set, Facts: f, Config: config.Default()})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRealDevices(t *testing.T) {
	var expected map[string]struct{ OS, Device string }
	load(t, filepath.Join(factsDir, "expected.json"), &expected)
	files, _ := filepath.Glob(filepath.Join(factsDir, "facts-*.json"))
	if len(files) == 0 {
		t.Fatal("no facts files")
	}
	for _, file := range files {
		name := filepath.Base(file)
		var f detect.Facts
		load(t, file, &f)
		p := resolve(t, profiles.Builtin(), &f)
		if want := expected[name]; p.OS.ID != want.OS || p.Device.ID != want.Device {
			t.Errorf("%s: got %s/%s, want %+v (%v)", name, p.OS.ID, p.Device.ID, want, p.Warnings)
		}
		if len(p.RomRoots) == 0 || p.DataDir == "" || p.DataDir[0] != '/' {
			t.Errorf("%s: roots %v, data dir %q", name, p.RomRoots, p.DataDir)
		}
		switch p.OS.ID {
		case "retropie":
			if !slices.Contains(p.Systems["md"], "megadrive") || !slices.Contains(p.Extensions["psx"], ".cue") {
				t.Errorf("%s: systems %v", name, p.Systems)
			}
		case "muos":
			if !slices.Contains(p.Systems["psx"], "Sony - PS1") || !slices.Contains(p.Systems["md"], "Sega - Genesis") {
				t.Errorf("%s: systems %v", name, p.Systems)
			}
		}
	}
}

func TestIncompleteFactsFallBack(t *testing.T) {
	for name, f := range map[string]*detect.Facts{
		"empty":     {},
		"plain Pi":  {DeviceTreeModel: "Raspberry Pi Zero 2 W Rev 1.0", GOARCH: "arm", Paths: map[string]bool{"/opt/retropie": true}},
		"tied OSes": {Paths: map[string]bool{"/opt/retropie": true, "/opt/muos": true, "/mnt/mmc/MUOS": true}, OSRelease: map[string]string{"ID": "debian"}},
	} {
		p := resolve(t, profiles.Builtin(), f)
		if p.Device.ID != genericDevice || len(p.Warnings) == 0 {
			t.Errorf("%s: got %s/%s %v", name, p.OS.ID, p.Device.ID, p.Warnings)
		}
		if name != "plain Pi" && p.OS.ID != genericOS {
			t.Errorf("%s: OS %s", name, p.OS.ID)
		}
	}
}

func TestExternalProfileOverrides(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "device"), 0o755)
	os.WriteFile(filepath.Join(dir, "device", "x.json"), []byte(`{"id":"gamepi20","name":"Mine","display":{"width":1,"height":2},"input":{"keymap":"k"}}`), 0o644)
	os.WriteFile(filepath.Join(dir, "device", "bad.json"), []byte(`{"id":"bad","typo":1}`), 0o644)
	set := profiles.Builtin()
	set.LoadExternal(dir)
	if set.Device["gamepi20"].Name != "Mine" || len(set.Warnings) != 1 {
		t.Fatalf("%q %v", set.Device["gamepi20"].Name, set.Warnings)
	}
}

func TestForcedProfile(t *testing.T) {
	cfg := config.Default()
	cfg.DeviceProfile = "rg35xx-h"
	p, err := Resolve(Options{Set: profiles.Builtin(), Facts: &detect.Facts{}, Config: cfg, OS: "muos"})
	if err != nil || p.OS.ID != "muos" || p.Device.ID != "rg35xx-h" {
		t.Fatal(p, err)
	}
	if _, err := Resolve(Options{Set: profiles.Builtin(), Facts: &detect.Facts{}, Config: cfg, OS: "nope"}); err == nil {
		t.Fatal("unknown profile accepted")
	}
}
