// Package platform picks the profiles that fit the machine and resolves them.
package platform

import (
	"fmt"
	"os"
	"path"
	"slices"
	"strings"

	"pixelbeam/internal/config"
	"pixelbeam/internal/detect"
	"pixelbeam/internal/profiles"
	"pixelbeam/internal/systems"
)

const (
	genericOS     = "generic-linux"
	genericDevice = "generic"
)

// NoRomFolder is the warning a desktop build withdraws once it has made one.
const NoRomFolder = "no ROM folder"

type Platform struct {
	OS         profiles.OS
	Device     profiles.Device
	Facts      *detect.Facts
	Config     config.Config
	RomRoots   []string            // existing, resolved
	Systems    map[string][]string // canonical id -> local folders
	Extensions map[string][]string // canonical id -> extensions from the OS config
	DataDir    string
	Score      int
	Results    []detect.Result // the eligible and partially matching profiles
	Warnings   []string
}

type Options struct {
	Set    *profiles.Set
	Facts  *detect.Facts
	Live   bool
	Config config.Config
	OS     string // forced OS profile, overrides Config
	Device string
	Roms   []string // forced ROM roots
}

func Resolve(o Options) (*Platform, error) {
	env := detect.Env{Facts: o.Facts, Live: o.Live}
	p := &Platform{Facts: o.Facts, Config: o.Config, Systems: map[string][]string{}, Extensions: map[string][]string{}}
	p.Warnings = append(p.Warnings, o.Set.Warnings...)

	osID, err := p.choose(env, "OS", forced(o.OS, o.Config.OSProfile), genericOS, keys(o.Set.OS),
		func(id string) (profiles.Match, bool) { return o.Set.OS[id].Match, true },
		func(id string) bool { _, ok := o.Set.OS[id]; return ok })
	if err != nil {
		return nil, err
	}
	p.OS = o.Set.OS[osID]

	devID, err := p.choose(env, "device", forced(o.Device, o.Config.DeviceProfile), genericDevice, keys(o.Set.Device),
		func(id string) (profiles.Match, bool) {
			d := o.Set.Device[id]
			fits := (len(d.OS) == 0 || slices.Contains(d.OS, osID)) &&
				(len(d.Arch) == 0 || slices.Contains(d.Arch, o.Facts.Arch()))
			return d.Match, fits
		},
		func(id string) bool { _, ok := o.Set.Device[id]; return ok })
	if err != nil {
		return nil, err
	}
	p.Device = o.Set.Device[devID]
	if p.Device.Display.Width == 0 && len(o.Facts.Framebuffers) > 0 {
		p.Device.Display.Width = int(o.Facts.Framebuffers[0].Width)
		p.Device.Display.Height = int(o.Facts.Framebuffers[0].Height)
	}

	p.DataDir = Expand(env, p.OS.Paths.DataDir)
	p.romRoots(env, o)
	p.systems(env)
	return p, nil
}

func forced(flag, cfg string) string {
	if flag != "" {
		return flag
	}
	if cfg == "auto" {
		return ""
	}
	return cfg
}

func keys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func (p *Platform) choose(env detect.Env, kind, want, fallback string, ids []string,
	match func(string) (profiles.Match, bool), known func(string) bool) (string, error) {
	if want != "" {
		if !known(want) {
			return "", fmt.Errorf("unknown %s profile: %q (available: %s)", kind, want, strings.Join(ids, ", "))
		}
		return want, nil
	}
	best, score, tie := "", -1, false
	for _, id := range ids {
		m, fits := match(id)
		if !fits {
			continue
		}
		r := env.Evaluate(id, m)
		if slices.ContainsFunc(r.Conditions, func(c detect.Condition) bool { return c.OK }) {
			p.Results = append(p.Results, r)
		}
		switch {
		case !r.Eligible:
		case r.Score > score:
			best, score, tie = id, r.Score, false
		case r.Score == score:
			tie = true
		}
	}
	if best == "" || tie {
		reason := "none matches"
		if tie {
			reason = "several match equally well"
		}
		p.Warnings = append(p.Warnings, fmt.Sprintf("%s profile: %s, falling back to %q", kind, reason, fallback))
		return fallback, nil
	}
	p.Score += score
	return best, nil
}

// homes lists the candidates for "~": under sudo the ROMs are not in $HOME.
func homes(f *detect.Facts) []string {
	var out []string
	if f.Home != "" {
		out = append(out, f.Home)
	}
	for _, r := range f.RomRoots {
		if h, ok := strings.CutSuffix(r.Path, "/RetroPie/roms"); ok && !slices.Contains(out, h) {
			out = append(out, h)
		}
	}
	return out
}

// Expand resolves "~" to the first home where the path exists.
func Expand(env detect.Env, p string) string {
	rest, ok := strings.CutPrefix(p, "~")
	if !ok {
		return p
	}
	list := homes(env.Facts)
	if len(list) == 0 {
		return p
	}
	for _, h := range list {
		if env.Exists(h + rest) {
			return h + rest
		}
	}
	return list[0] + rest
}

// ForRomDir fills the {romDir} placeholder of the saves and states paths.
func ForRomDir(template, romDir string) string {
	return strings.ReplaceAll(template, "{romDir}", romDir)
}

func (p *Platform) romRoots(env detect.Env, o Options) {
	candidates, explicit := p.OS.Paths.RomRoots, false
	if len(o.Config.RomRoots) > 0 {
		candidates, explicit = o.Config.RomRoots, true
	}
	if len(o.Roms) > 0 {
		candidates, explicit = o.Roms, true
	}
	for _, c := range candidates {
		dir := Expand(env, c)
		// Explicit roots are local ones, even when the facts come from a file.
		_, err := os.Stat(dir)
		if (explicit && err == nil) || (!explicit && env.Exists(dir)) {
			p.RomRoots = append(p.RomRoots, dir)
		} else if explicit {
			p.Warnings = append(p.Warnings, "ROM folder does not exist: "+c)
		}
	}
	if len(p.RomRoots) == 0 {
		p.Warnings = append(p.Warnings, NoRomFolder)
	}
}

func (p *Platform) folderNames(env detect.Env, root string) []string {
	var out []string
	for _, r := range env.Facts.RomRoots {
		if r.Path == root {
			for _, f := range r.Folders {
				out = append(out, f.Name)
			}
			return out
		}
	}
	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		if info, err := os.Stat(path.Join(root, e.Name())); err == nil && info.IsDir() {
			out = append(out, e.Name())
		}
	}
	return out
}

func (p *Platform) systems(env detect.Env) {
	add := func(id, folder string) {
		if !slices.Contains(p.Systems[id], folder) {
			p.Systems[id] = append(p.Systems[id], folder)
		}
	}
	p.esSystems(env, add)
	for _, root := range p.RomRoots {
		for _, name := range p.folderNames(env, root) {
			if !strings.HasPrefix(name, ".") && !strings.EqualFold(name, "ports") {
				add(systems.Lookup(p.OS.SystemFolders, name), name)
			}
		}
	}
}

// esSystems reads the folders and extensions from EmulationStation. The first
// configured file that exists replaces the later ones, as ES itself does.
func (p *Platform) esSystems(env detect.Env, add func(id, folder string)) {
	if p.OS.SystemSource.Type != "es_systems" {
		return
	}
	for _, file := range p.OS.SystemSource.Files {
		file = Expand(env, file)
		found := false
		for _, s := range env.Facts.ESSystems {
			if s.File != file {
				continue
			}
			found = true
			if s.Name == "ports" || s.Name == "retropie" {
				continue
			}
			id := systems.Lookup(p.OS.SystemFolders, s.Name)
			add(id, path.Base(s.Path))
			for _, ext := range strings.Fields(strings.ToLower(s.Extension)) {
				if !slices.Contains(p.Extensions[id], ext) {
					p.Extensions[id] = append(p.Extensions[id], ext)
				}
			}
		}
		if found {
			return
		}
	}
	p.Warnings = append(p.Warnings, "cannot read es_systems.cfg, using the built-in system table")
}
