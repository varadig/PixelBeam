package detect

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, root, name, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCollectFakeRoot(t *testing.T) {
	root := t.TempDir()
	write(t, root, "/etc/os-release", "ID=raspbian\nPRETTY_NAME=\"Raspbian 10\"\n")
	write(t, root, "/proc/device-tree/model", "Raspberry Pi Zero W Rev 1.1\x00")
	write(t, root, "/proc/meminfo", "MemTotal:  443080 kB\n")
	write(t, root, "/home/pi/RetroPie/roms/snes/Árvíztűrő.SFC", "x")
	write(t, root, "/home/pi/RetroPie/roms/snes/sub/b.smc", "x")
	write(t, root, "/etc/emulationstation/es_systems.cfg",
		`<systemList><system><name>snes</name><path>/home/pi/RetroPie/roms/snes</path><extension>.sfc .smc</extension></system></systemList>`)
	write(t, root, "/opt/muos/config/version.txt", "2405\n")
	write(t, root, "/opt/muos/config/network/pass", "hunter2")
	write(t, root, "/opt/muos/config/misc.ini", "a=1\nwifi_password=hunter2\n")
	write(t, root, "/mnt/mmc/MUOS/application/Demo/mux_launch.sh", "#!/bin/sh\n")

	write(t, root, "/opt/muos/config/bluetooth/scan", "08:A6:F7:33:7B:36 Neighbour\n")
	write(t, root, "/opt/muos/config/other", "dev AA:BB:CC:DD:EE:FF\n")

	f := collectFrom(root)

	if f.OSRelease["PRETTY_NAME"] != "Raspbian 10" || f.DeviceTreeModel != "Raspberry Pi Zero W Rev 1.1" || f.MemTotalKB != 443080 {
		t.Errorf("system facts: %+v %q %d", f.OSRelease, f.DeviceTreeModel, f.MemTotalKB)
	}
	if len(f.ESSystems) != 1 || f.ESSystems[0].Name != "snes" {
		t.Errorf("es systems: %+v", f.ESSystems)
	}
	if len(f.RomRoots) != 1 || len(f.RomRoots[0].Folders) != 1 {
		t.Fatalf("rom roots: %+v", f.RomRoots)
	}
	if s := f.RomRoots[0].Folders[0]; s.Files != 2 || s.Extensions[".sfc"] != 1 || s.Extensions[".smc"] != 1 {
		t.Errorf("folder: %+v", s)
	}
	out, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "hunter2") {
		t.Error("password leaked into facts")
	}
	if strings.Contains(string(out), "Neighbour") || strings.Contains(string(out), "AA:BB:CC") {
		t.Error("bluetooth data leaked into facts")
	}
	for _, want := range []string{"2405", "/mnt/mmc/MUOS/application/Demo/mux_launch.sh"} {
		if !strings.Contains(string(out), want) {
			t.Errorf("missing %q", want)
		}
	}
}

func TestPatternRGB565(t *testing.T) {
	fb := Framebuffer{Width: 320, Height: 240, BPP: 16, Stride: 640,
		Red: Bitfield{11, 5}, Green: Bitfield{5, 6}, Blue: Bitfield{0, 5}}
	out, err := testPattern(fb)
	if err != nil {
		t.Fatal(err)
	}
	px := func(x, y int) uint16 { return uint16(out[y*640+x*2]) | uint16(out[y*640+x*2+1])<<8 }
	for _, c := range []struct {
		x, y int
		want uint16
	}{{0, 0, 0xffff}, {10, 10, 0xffff}, {50, 120, 0xf800}, {160, 120, 0x07e0}, {270, 120, 0x001f}} {
		if got := px(c.x, c.y); got != c.want {
			t.Errorf("(%d,%d) = %04x, want %04x", c.x, c.y, got, c.want)
		}
	}
}
