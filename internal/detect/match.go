package detect

import (
	"encoding/json"
	"io"
	"os"
	"regexp"
	"slices"

	"pixelbeam/internal/profiles"
)

// Env answers the matchers. Live is set only on the machine the facts describe,
// where paths that were not sampled can still be looked up.
type Env struct {
	Facts *Facts
	Live  bool
}

type Condition struct {
	Text     string
	Required bool
	OK       bool
}

type Result struct {
	ID         string
	Eligible   bool
	Score      int
	Conditions []Condition
}

// Evaluate requires every "all" condition and, if there are "any" conditions,
// at least one of them; the score is the number of "any" hits.
func (e Env) Evaluate(id string, m profiles.Match) Result {
	r := Result{ID: id, Eligible: len(m.All)+len(m.Any) > 0}
	add := func(x profiles.Matcher, required bool) bool {
		text, _ := json.Marshal(x)
		ok := e.match(x)
		r.Conditions = append(r.Conditions, Condition{string(text), required, ok})
		return ok
	}
	for _, x := range m.All {
		if !add(x, true) {
			r.Eligible = false
		}
	}
	for _, x := range m.Any {
		if add(x, false) {
			r.Score++
		}
	}
	if len(m.Any) > 0 && r.Score == 0 {
		r.Eligible = false
	}
	return r
}

func (e Env) Exists(path string) bool {
	f := e.Facts
	if f.Paths[path] ||
		slices.ContainsFunc(f.Samples, func(s Sample) bool { return s.Path == path }) ||
		slices.ContainsFunc(f.RomRoots, func(r RomRoot) bool { return r.Path == path }) {
		return true
	}
	if !e.Live {
		return false
	}
	_, err := os.Stat(path)
	return err == nil
}

func (e Env) content(path string) (string, bool) {
	for _, s := range e.Facts.Samples {
		if s.Path == path {
			return s.Content, true
		}
	}
	if !e.Live || sensitivePath.MatchString(path) {
		return "", false
	}
	file, err := os.Open(path)
	if err != nil {
		return "", false
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 1<<20))
	return string(data), err == nil
}

func (e Env) match(m profiles.Matcher) bool {
	f := e.Facts
	like := func(pattern, s string) bool {
		ok, err := regexp.MatchString(pattern, s)
		return err == nil && ok
	}
	switch {
	case m.PathExists != "":
		return e.Exists(m.PathExists)
	case m.FileContains != nil:
		s, ok := e.content(m.FileContains.Path)
		return ok && like(m.FileContains.Regex, s)
	case m.OSRelease != nil:
		for k, p := range m.OSRelease {
			if v, ok := f.OSRelease[k]; !ok || !like("^(?:"+p+")$", v) {
				return false
			}
		}
		return len(m.OSRelease) > 0
	case m.DeviceTreeModel != "":
		return like(m.DeviceTreeModel, f.DeviceTreeModel)
	case m.CPUInfo != nil:
		for k, p := range m.CPUInfo {
			if v, ok := f.CPUInfo[k]; !ok || !like(p, v) {
				return false
			}
		}
		return len(m.CPUInfo) > 0
	case m.Arch != "":
		return like("^(?:"+m.Arch+")$", f.Arch())
	case m.ProcessRunning != "":
		return slices.ContainsFunc(f.Processes, func(p string) bool { return like(m.ProcessRunning, p) })
	case m.InputName != "":
		return slices.ContainsFunc(f.Inputs, func(d InputDevice) bool { return like(m.InputName, d.Name) })
	case m.FBResolution != nil:
		return slices.ContainsFunc(f.Framebuffers, func(b Framebuffer) bool {
			return b.Width == m.FBResolution.W && b.Height == m.FBResolution.H
		})
	case m.HasAnalog != nil:
		analog := slices.ContainsFunc(f.Inputs, func(d InputDevice) bool {
			return slices.ContainsFunc(d.Abs, func(a AbsAxis) bool { return a.Code == 0 && int64(a.Max)-int64(a.Min) > 2 })
		})
		return analog == *m.HasAnalog
	}
	return false
}

// Arch is the kernel's machine name, or its equivalent derived from GOARCH.
func (f *Facts) Arch() string {
	if f.Kernel.Machine != "" {
		return f.Kernel.Machine
	}
	switch f.GOARCH {
	case "arm":
		return "armv7l"
	case "arm64":
		return "aarch64"
	case "amd64":
		return "x86_64"
	}
	return f.GOARCH
}
