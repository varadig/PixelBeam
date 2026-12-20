// Package profiles loads the OS and device profiles.
package profiles

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"regexp"

	profiledata "pixelbeam/profiles"
)

type Matcher struct {
	PathExists   string `json:"pathExists,omitempty"`
	FileContains *struct {
		Path  string `json:"path"`
		Regex string `json:"regex"`
	} `json:"fileContains,omitempty"`
	OSRelease       map[string]string `json:"osRelease,omitempty"`
	DeviceTreeModel string            `json:"deviceTreeModel,omitempty"`
	CPUInfo         map[string]string `json:"cpuinfo,omitempty"`
	Arch            string            `json:"arch,omitempty"`
	ProcessRunning  string            `json:"processRunning,omitempty"`
	InputName       string            `json:"inputName,omitempty"`
	FBResolution    *struct {
		W uint32 `json:"w"`
		H uint32 `json:"h"`
	} `json:"fbResolution,omitempty"`
	HasAnalog *bool `json:"hasAnalog,omitempty"`
}

type Match struct {
	All []Matcher `json:"all"`
	Any []Matcher `json:"any"`
}

type OS struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Match Match  `json:"match"`
	Paths struct {
		RomRoots []string `json:"romRoots"`
		BIOS     string   `json:"bios"`
		Saves    string   `json:"saves"`
		States   string   `json:"states"`
		Pickles  string   `json:"pickles"`
		Media    string   `json:"media"`
		DataDir  string   `json:"dataDir"`
	} `json:"paths"`
	SystemSource struct {
		Type  string   `json:"type"`
		Files []string `json:"files"`
	} `json:"systemSource"`
	SystemFolders        map[string][]string `json:"systemFolders"`
	CreateMissingFolders bool                `json:"createMissingFolders"`
	Launcher             struct {
		Type string `json:"type"`
		Dir  string `json:"dir"`
	} `json:"launcher"`
}

type Device struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	OS      []string `json:"os"`
	Match   Match    `json:"match"`
	Arch    []string `json:"arch"`
	Display struct {
		Width    int    `json:"width"`
		Height   int    `json:"height"`
		Rotation int    `json:"rotation"`
		FB       string `json:"fb"`
	} `json:"display"`
	Input struct {
		Keymap string `json:"keymap"`
		Analog bool   `json:"analog"`
	} `json:"input"`
	Network struct {
		WiFi  bool   `json:"wifi"`
		Iface string `json:"iface"`
	} `json:"network"`
}

type Set struct {
	OS       map[string]OS
	Device   map[string]Device
	Warnings []string
}

// Builtin panics on an invalid embedded profile: the tests rule that out.
func Builtin() *Set {
	s := &Set{OS: map[string]OS{}, Device: map[string]Device{}}
	s.load(profiledata.FS)
	if len(s.Warnings) > 0 {
		panic(s.Warnings[0])
	}
	return s
}

// LoadExternal adds the profiles under dir/{os,device}; an equal id replaces
// the built-in one. Invalid files are skipped with a warning.
func (s *Set) LoadExternal(dir string) {
	s.load(os.DirFS(dir))
}

func (s *Set) load(fsys fs.FS) {
	for _, kind := range []string{"os", "device"} {
		files, _ := fs.Glob(fsys, path.Join(kind, "*.json"))
		for _, name := range files {
			if err := s.add(fsys, kind, name); err != nil {
				s.Warnings = append(s.Warnings, fmt.Sprintf("invalid profile (%s): %v", name, err))
			}
		}
	}
}

func (s *Set) add(fsys fs.FS, kind, name string) error {
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return err
	}
	if err := Validate(kind, data); err != nil {
		return err
	}
	if kind == "os" {
		var p OS
		if err := json.Unmarshal(data, &p); err != nil {
			return err
		}
		if err := p.Match.check(); err != nil {
			return err
		}
		s.OS[p.ID] = p
		return nil
	}
	var p Device
	if err := json.Unmarshal(data, &p); err != nil {
		return err
	}
	if err := p.Match.check(); err != nil {
		return err
	}
	s.Device[p.ID] = p
	return nil
}

func (m Match) check() error {
	for _, x := range append(append([]Matcher{}, m.All...), m.Any...) {
		patterns := []string{x.DeviceTreeModel, x.Arch, x.ProcessRunning, x.InputName}
		if x.FileContains != nil {
			patterns = append(patterns, x.FileContains.Regex)
		}
		for _, v := range x.OSRelease {
			patterns = append(patterns, v)
		}
		for _, v := range x.CPUInfo {
			patterns = append(patterns, v)
		}
		for _, p := range patterns {
			if _, err := regexp.Compile(p); err != nil {
				return err
			}
		}
	}
	return nil
}
