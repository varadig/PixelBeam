package netplay

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// FindRetroArch looks for the RetroArch that a user of a desktop installed
// themselves. hint is a folder or the program itself, from the config, and is
// tried first. nil: not found.
func FindRetroArch(hint string) *Runtime {
	if runtime.GOOS == "windows" {
		return findWindows(hint)
	}
	return findUnix(hint)
}

func findWindows(hint string) *Runtime {
	var dirs []string
	if hint != "" {
		if strings.EqualFold(filepath.Ext(hint), ".exe") {
			hint = filepath.Dir(hint)
		}
		dirs = append(dirs, hint)
	}
	env := func(name string) string { return os.Getenv(name) }
	for _, d := range [][2]string{
		{"APPDATA", "RetroArch"}, {"LOCALAPPDATA", "RetroArch"},
		{"ProgramFiles", "RetroArch-Win64"}, {"ProgramFiles", "RetroArch"},
		{"ProgramFiles(x86)", `Steam\steamapps\common\RetroArch`},
		{"USERPROFILE", "RetroArch-Win64"}, {"USERPROFILE", "RetroArch"},
		{"SystemDrive", `\RetroArch-Win64`}, {"SystemDrive", `\RetroArch`},
		{"SystemDrive", `\RetroBat\emulators\retroarch`},
	} {
		if base := env(d[0]); base != "" {
			dirs = append(dirs, filepath.Join(base+string(filepath.Separator), d[1]))
		}
	}
	if exe, err := exec.LookPath("retroarch.exe"); err == nil {
		dirs = append(dirs, filepath.Dir(exe))
	}
	for _, dir := range dirs {
		exe := filepath.Join(dir, "retroarch.exe")
		if info, err := os.Stat(exe); err != nil || info.IsDir() {
			continue
		}
		if info, err := os.Stat(filepath.Join(dir, "cores")); err != nil || !info.IsDir() {
			continue
		}
		return &Runtime{Cores: filepath.Join(dir, "cores", "*"+coreName+".dll"), Ext: ".dll", Exe: exe}
	}
	return nil
}

// findUnix looks for a RetroArch of a distribution or of the user's own, and
// for the cores where such an installation keeps them. A RetroArch inside a
// Flatpak or a Snap cannot read our files freely, so it is not looked for.
func findUnix(hint string) *Runtime {
	home, _ := os.UserHomeDir()
	var exes, coreDirs []string
	if hint != "" {
		if info, err := os.Stat(hint); err == nil && info.IsDir() {
			exes = append(exes, filepath.Join(hint, "retroarch"))
			coreDirs = append(coreDirs, filepath.Join(hint, "cores"))
		} else {
			exes = append(exes, hint)
			coreDirs = append(coreDirs, filepath.Join(filepath.Dir(hint), "cores"))
		}
	}
	if exe, err := exec.LookPath("retroarch"); err == nil {
		exes = append(exes, exe)
	}
	exes = append(exes, "/usr/games/retroarch", "/usr/bin/retroarch", "/usr/local/bin/retroarch", "/opt/retroarch/retroarch")
	coreDirs = append(coreDirs,
		"/usr/lib/x86_64-linux-gnu/libretro", "/usr/lib/aarch64-linux-gnu/libretro", "/usr/lib/i386-linux-gnu/libretro",
		"/usr/lib/libretro", "/usr/lib64/libretro", "/usr/local/lib/libretro")
	if home != "" {
		exes = append(exes, filepath.Join(home, ".local", "bin", "retroarch"))
		// Where RetroArch's own core downloader puts them.
		coreDirs = append([]string{filepath.Join(home, ".config", "retroarch", "cores")}, coreDirs...)
	}
	for _, exe := range exes {
		if info, err := os.Stat(exe); err != nil || info.IsDir() || info.Mode()&0o111 == 0 {
			continue
		}
		var globs []string
		for _, d := range coreDirs {
			if info, err := os.Stat(d); err == nil && info.IsDir() {
				globs = append(globs, filepath.Join(d, "*"+coreName+".so"))
			}
		}
		return &Runtime{Cores: strings.Join(globs, string(os.PathListSeparator)), Exe: exe}
	}
	return nil
}
