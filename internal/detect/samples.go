package detect

import (
	"encoding/xml"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

func redact(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if sensitiveLine.MatchString(l) {
			lines[i] = "[redacted]"
		}
	}
	return macAddress.ReplaceAllString(strings.Join(lines, "\n"), "[mac]")
}

// sample records p if it exists; files get their head, directories their entry names.
func (c *collector) sample(p string) {
	info, err := os.Stat(c.p(p))
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			c.fail(p, err)
		}
		return
	}
	s := Sample{Path: p, IsDir: info.IsDir(), Mode: info.Mode().String(), Size: info.Size()}
	switch {
	case info.IsDir():
		entries, err := os.ReadDir(c.p(p))
		if err != nil {
			c.fail(p, err)
		}
		for _, e := range entries[:min(len(entries), maxEntries)] {
			s.Entries = append(s.Entries, e.Name())
		}
	case info.Mode().IsRegular() && !sensitivePath.MatchString(p):
		if data, ok := c.read(p); ok && !strings.ContainsRune(data[:min(len(data), 512)], 0) {
			limit := maxContent
			if path.Base(p) == "assign.json" {
				limit *= 8
			}
			s.Content = redact(data[:min(len(data), limit)])
		}
	}
	c.f.Samples = append(c.f.Samples, s)
}

func (c *collector) sampleTree(dir string, depth, limit int) {
	entries, err := os.ReadDir(c.p(dir))
	if err != nil {
		return
	}
	for _, e := range entries {
		p := path.Join(dir, e.Name())
		if limit <= 0 || sensitivePath.MatchString(p) {
			continue
		}
		if !e.IsDir() {
			c.sample(p)
			limit--
		} else if depth > 1 {
			before := len(c.f.Samples)
			c.sampleTree(p, depth-1, limit)
			limit -= len(c.f.Samples) - before
		}
	}
}

func (c *collector) retropie() {
	for _, p := range []string{
		"/opt/retropie", "/opt/retropie/VERSION", "/opt/retropie/configs",
		"/boot/config.txt", "/boot/firmware/config.txt", "/etc/rc.local",
		"/etc/systemd/system/fbcp.service", "/lib/systemd/system/fbcp.service",
	} {
		c.sample(p)
	}
	cfgs := []string{"/etc/emulationstation/es_systems.cfg"}
	for _, h := range c.homes {
		cfgs = append(cfgs, h+"/.emulationstation/es_systems.cfg")
		for _, rel := range []string{
			"/RetroPie/roms/ports", "/RetroPie/BIOS", "/.emulationstation/gamelists",
			"/.emulationstation/downloaded_media", "/.emulationstation/downloaded_images",
		} {
			c.sample(h + rel)
		}
	}
	for _, file := range cfgs {
		s, ok := c.read(file)
		if !ok {
			continue
		}
		var list struct {
			System []struct {
				Name      string `xml:"name"`
				Path      string `xml:"path"`
				Extension string `xml:"extension"`
			} `xml:"system"`
		}
		if err := xml.Unmarshal([]byte(s), &list); err != nil {
			c.fail(file, err)
		}
		for _, sys := range list.System {
			c.f.ESSystems = append(c.f.ESSystems, ESSystem{file, sys.Name, sys.Path, sys.Extension})
		}
	}
}

func (c *collector) muos() {
	// The launch script format and storage layout differ between muOS
	// versions, hence the several candidate bases.
	bases := []string{"/mnt/mmc/MUOS", "/mnt/sdcard/MUOS", "/opt/muos/share", "/run/muos/storage"}
	c.sample("/opt/muos")
	c.sampleTree("/opt/muos/config", 3, 150)
	c.sampleTree("/opt/muos/device", 4, 150)
	for _, base := range bases {
		for _, rel := range []string{"", "/application", "/bios", "/save/file", "/save/state", "/info", "/info/catalogue", "/info/core", "/info/assign", "/info/assign/assign.json", "/info/override", "/info/name"} {
			c.sample(base + rel)
		}
		scripts, _ := filepath.Glob(c.p(base+"/application") + "/*/mux_launch.sh")
		for _, m := range scripts[:min(len(scripts), 3)] {
			dir := base + "/application/" + filepath.Base(filepath.Dir(m))
			c.sample(dir)
			c.sample(dir + "/mux_launch.sh")
		}
		c.sampleTree(base+"/info/assign", 2, 12)
		cores, _ := os.ReadDir(c.p(base + "/info/core"))
		for _, e := range cores[:min(len(cores), 8)] {
			p := base + "/info/core/" + e.Name()
			c.sample(p)
			c.sampleTree(p, 1, 3)
		}
	}
}

func (c *collector) romRoots() {
	roots := []string{"/mnt/mmc/ROMS", "/mnt/sdcard/ROMS", "/mnt/usb/ROMS", "/mnt/union/ROMS", "/userdata/roms", "/storage/roms"}
	for _, h := range c.homes {
		roots = append(roots, h+"/RetroPie/roms")
	}
	for _, root := range roots {
		entries, err := os.ReadDir(c.p(root))
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				c.fail(root, err)
			}
			continue
		}
		r := RomRoot{Path: root}
		for _, e := range entries {
			dir := c.p(root + "/" + e.Name())
			if info, err := os.Stat(dir); err != nil || !info.IsDir() {
				continue
			}
			r.Folders = append(r.Folders, c.scanFolder(dir, e.Name()))
		}
		c.f.RomRoots = append(c.f.RomRoots, r)
	}
}

func (c *collector) scanFolder(dir, name string) RomFolder {
	folder := RomFolder{Name: name, Extensions: map[string]int{}}
	// A trailing separator makes WalkDir follow a symlinked system folder.
	err := filepath.WalkDir(dir+string(filepath.Separator), func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		folder.Files++
		folder.Extensions[strings.ToLower(filepath.Ext(d.Name()))]++
		if folder.Files >= maxRomFiles {
			return fs.SkipAll
		}
		return nil
	})
	if err != nil {
		c.fail(dir, err)
	}
	return folder
}
