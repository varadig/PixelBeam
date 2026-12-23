package netplay

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func fake(t *testing.T, script string, names ...string) *Runtime {
	t.Helper()
	dir := t.TempDir()
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n+coreName+".so"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return &Runtime{Cores: filepath.Join(dir, "*"+coreName+".so"), Script: script}
}

func TestCores(t *testing.T) {
	r := fake(t, "", "nestopia", "fceumm", "genesis_plus_gx", "mgba")
	have := r.Installed()
	if !slices.Equal(have, []string{"fceumm", "genesis_plus_gx", "nestopia"}) {
		t.Fatal(have)
	}
	if got := Common("nes", have, []string{"nestopia", "fceumm"}); !slices.Equal(got, []string{"fceumm", "nestopia"}) {
		t.Fatal(got)
	}
	if got := Common("nes", have, []string{"nestopia"}); !slices.Equal(got, []string{"nestopia"}) {
		t.Fatal(got)
	}
	if len(Common("gba", have, have)) != 0 {
		t.Fatal("gba has one player")
	}
	var none *Runtime
	if len(none.Installed()) != 0 {
		t.Fatal("cores without a runtime")
	}
}

func TestRun(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	r := fake(t, `printf '%s\n' "$@" "$PLAY_ROM" "$PLAY_FOLDER"; cat "$PLAY_CONFIG"`, "fceumm")
	var out bytes.Buffer
	s := Session{Host: "10.0.0.2", Core: "fceumm", ROM: "/roms/It's $(a) game.nes", Folder: "nes", Name: `Gábor's "Pi"`}
	if _, err := r.Run(s, &out); err != nil {
		t.Fatal(err, out.String())
	}
	want := "-C\n10.0.0.2\n--port\n55435\n--nick\n" + s.Name + "\n" + s.ROM + "\nnes\n"
	if !strings.HasPrefix(out.String(), want) {
		t.Fatal(out.String())
	}
	for _, line := range []string{`netplay_public_announce = "false"`, `netplay_nat_traversal = "false"`, `savestate_auto_save = "false"`, `log_to_file = "false"`, `core_info_savestate_bypass = "true"`, `netplay_input_latency_frames_min = "2"`, `netplay_input_latency_frames_range = "3"`} {
		if !strings.Contains(out.String(), line) {
			t.Fatal("missing", line)
		}
	}
	if _, err := r.Run(Session{Core: "../x"}, &out); err == nil {
		t.Fatal("unknown core started")
	}
}

func TestOutcome(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	for name, c := range map[string]struct {
		log    string
		joined bool
		reason string
	}{
		"guest":  {"[INFO] [Netplay] Connected to: \"Pi\"\n[INFO] [Netplay] You have joined as player 2 (ping: 8 ms)\nexit 1\n", true, ""},
		"host":   {"[INFO] [Netplay] You have joined as player 1\n", true, ""},
		"refuse": {"[ERROR] [Netplay] Failed to connect to server.\n[ERROR] [Netplay] Different cores.\n", false, "Different cores."},
		"size":   {"[INFO] [Netplay] Connected to: \"Pi\"\n[ERROR] [Netplay] Netplay state load with an unexpected save state size.\n", true, ""},
		"none":   {"[INFO] [Config] Looking for config\n", false, ""},
	} {
		r := fake(t, "cat <<'EOF'\n"+c.log+"EOF\nexit 1", "fceumm")
		out, err := r.Run(Session{Core: "fceumm"}, io.Discard)
		if _, ok := err.(*exec.ExitError); !ok || out.Joined != c.joined || out.Reason != c.reason || out.Mismatch != (name == "size") {
			t.Fatal(name, out, err)
		}
	}
}

func TestOpen(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	dir := t.TempDir()
	r := &Runtime{Wake: `[ "$PLAY_APPDIR" = /busy ] && exit 3; echo hi >"$PLAY_APPDIR/out"`}
	if err := r.Open("/busy"); err != ErrBusy {
		t.Fatal(err)
	}
	if err := r.Open(dir); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "out")); string(got) != "hi\n" {
		t.Fatal(string(got))
	}
	var none *Runtime
	if none.CanWake() || none.Open(dir) != ErrBusy {
		t.Fatal("no runtime")
	}
}

func TestSameBits(t *testing.T) {
	all := []string{"genesis_plus_gx", "picodrive"}
	if got := SameBits(all, 32, 64); !slices.Equal(got, []string{"picodrive"}) {
		t.Fatal(got)
	}
	if got := SameBits(all, 64, 64); !slices.Equal(got, all) {
		t.Fatal(got)
	}
	if got := SameBits(all, 64, 0); !slices.Equal(got, all) {
		t.Fatal("an older peer does not say")
	}
}

// The scripts run on the devices: at least read them with the shell.
func TestScriptsParse(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	for name, script := range map[string]string{
		"muos": muos, "retropie": retropie, "muos wake": muosWake, "retropie wake": retropieWake,
	} {
		cmd := exec.Command("sh", "-n")
		cmd.Stdin = strings.NewReader(script)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(name, err, string(out))
		}
	}
}
