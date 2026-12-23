// Package netplay starts RetroArch for two devices playing one game together.
// RetroArch keeps the games in step; this finds the cores and runs it.
package netplay

import (
	"bytes"
	"cmp"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// Port is RetroArch's default; the host listens on it.
const Port = 55435

// DefaultDelay is how many frames the own input is held back at least, so that
// the other side's input has mostly arrived when it is needed. Without it every
// late packet makes RetroArch go back and compute the frames again, which a
// small device feels as a stutter. A frame is 17 ms; RetroArch adds more by
// itself, up to delayRange frames, when the ping asks for it.
const (
	DefaultDelay = 2
	delayRange   = 3
)

const coreName = "_libretro"

// Systems without a second controller port, and those too heavy to replay
// several frames at once, are left out. The first core both sides have is used.
var cores = map[string][]string{
	"nes":       {"fceumm", "nestopia"},
	"fds":       {"fceumm", "nestopia"},
	"snes":      {"snes9x2010", "snes9x2005", "snes9x2002", "snes9x"},
	"md":        {"genesis_plus_gx", "picodrive"},
	"sms":       {"genesis_plus_gx", "picodrive"},
	"pce":       {"mednafen_pce_fast"},
	"arcade":    {"fbneo", "mame2003_plus", "mame2003"},
	"neogeo":    {"fbneo"},
	"atari2600": {"stella2014", "stella"},
}

func Playable(system string) bool { return len(cores[system]) > 0 }

// Common lists the cores for a system that both sides have, best first.
func Common(system string, a, b []string) []string {
	return slices.DeleteFunc(slices.Clone(cores[system]), func(c string) bool {
		return !slices.Contains(a, c) || !slices.Contains(b, c)
	})
}

// platformBound lists the cores that keep their state in a way that RetroArch
// refuses between a 32 and a 64 bit device: "This core does not support netplay
// between different platforms". Measured between a 32 bit RetroPie and a 64 bit
// muOS; the other cores of the table passed, or failed for another reason.
var platformBound = map[string]bool{"genesis_plus_gx": true}

// SameBits drops what does not work when one side is 32 and the other 64 bit.
func SameBits(list []string, mine, theirs int) []string {
	if mine == theirs || mine == 0 || theirs == 0 {
		return list
	}
	return slices.DeleteFunc(slices.Clone(list), func(c string) bool { return platformBound[c] })
}

// Runtime is how RetroArch is installed on an operating system.
type Runtime struct {
	Cores  string // globs of the core files, as a path list; the first of a name wins
	Ext    string // of the core files; ".so" if empty
	Script string // shell script that starts RetroArch; empty: Exe is run directly
	Wake   string // opens PixelBeam from the menu of the device; exit code 3: a game is running
	Exe    string // RetroArch's program, where there is no shell to run a script
	Delay  int    // frames of input delay at least; 0: DefaultDelay
}

// ErrBusy: the device is not at its menu, so PixelBeam cannot be opened.
var ErrBusy = errors.New("not at the menu")

//go:embed muos.sh
var muos string

//go:embed retropie.sh
var retropie string

//go:embed muos_wake.sh
var muosWake string

//go:embed retropie_wake.sh
var retropieWake string

// ForOS returns nil where playing together is not supported.
func ForOS(id string) *Runtime {
	switch id {
	case "muos":
		return &Runtime{Cores: "/opt/muos/share/core/*" + coreName + ".so", Script: muos, Wake: muosWake}
	case "retropie":
		return &Runtime{Cores: "/opt/retropie/libretrocores/*/*" + coreName + ".so", Script: retropie, Wake: retropieWake}
	}
	return nil
}

// Supported tells whether a peer may be able to play with us.
func Supported(os string) bool {
	return ForOS(os) != nil || os == "windows" || os == "generic-linux"
}

func (r *Runtime) files() map[string]string {
	out := map[string]string{}
	if r == nil {
		return out
	}
	for _, glob := range filepath.SplitList(r.Cores) {
		paths, _ := filepath.Glob(glob)
		for _, p := range paths {
			name := strings.TrimSuffix(filepath.Base(p), coreName+cmp.Or(r.Ext, ".so"))
			if out[name] == "" {
				out[name] = p
			}
		}
	}
	return out
}

// Installed lists the cores of this device that can be used.
func (r *Runtime) Installed() []string {
	files, out := r.files(), []string{}
	for _, list := range cores {
		for _, c := range list {
			if files[c] != "" && !slices.Contains(out, c) {
				out = append(out, c)
			}
		}
	}
	slices.Sort(out)
	return out
}

// Session is one game to start.
type Session struct {
	Host   string // address to join; empty: we host
	Core   string
	ROM    string
	Folder string // system folder
	Name   string // shown to the other player
}

// The user's own RetroArch settings announce a hosted game in the public lobby
// and open a port on the router. The saves are kept apart because the guest gets
// the host's memory, which must not replace the guest's save.
func settings(dir string, toFile bool, delay int) string {
	var b strings.Builder
	for _, kv := range [][2]string{
		{"netplay_public_announce", "false"},
		{"netplay_nat_traversal", "false"},
		{"netplay_use_mitm_server", "false"},
		{"netplay_start_as_spectator", "false"},
		{"netplay_password", ""},
		{"netplay_spectate_password", ""},
		{"netplay_max_connections", "1"},
		{"netplay_input_latency_frames_min", fmt.Sprint(delay)},
		{"netplay_input_latency_frames_range", fmt.Sprint(delayRange)},
		{"savestate_auto_load", "false"},
		{"savestate_auto_save", "false"},
		{"savefiles_in_content_dir", "false"},
		{"savestates_in_content_dir", "false"},
		{"savefile_directory", dir},
		{"savestate_directory", dir},
		{"run_ahead_enabled", "false"},
		{"rewind_enable", "false"},
		{"config_save_on_exit", "false"},
		// The core descriptions of RetroPie do not all call the cores deterministic,
		// and RetroArch then refuses to host. The cores of this package are known to be.
		{"core_info_savestate_bypass", "true"},
		// muOS writes the log to a file; Run reads it from the output, or from the
		// file where a program started directly may have no output to read.
		{"log_to_file", fmt.Sprint(toFile)},
		{"log_dir", dir},
		{"log_to_file_timestamp", "false"},
	} {
		fmt.Fprintf(&b, "%s = %q\n", kv[0], kv[1])
	}
	return b.String()
}

func (s Session) args() []string {
	mode := []string{"-H"}
	if s.Host != "" {
		mode = []string{"-C", s.Host}
	}
	return append(mode, "--port", fmt.Sprint(Port), "--nick", s.Name)
}

// Outcome tells what RetroArch's log says. The exit code cannot: muOS's launcher
// ends with 1 after a game that went well.
type Outcome struct {
	Seen     bool   // there was a log to read at all
	Joined   bool   // the session was set up
	Mismatch bool   // the two cores keep their state in different sizes: other versions
	Reason   string // the last netplay error, if any
}

// scanner reads the log line by line as it passes through.
type scanner struct {
	out Outcome
	buf bytes.Buffer
}

func (s *scanner) Write(p []byte) (int, error) {
	s.out.Seen = s.out.Seen || len(p) > 0
	s.buf.Write(p)
	for {
		line, err := s.buf.ReadString('\n')
		if err != nil {
			s.buf.WriteString(line)
			return len(p), nil
		}
		s.line(line)
	}
}

func (s *scanner) line(l string) {
	switch {
	case strings.Contains(l, "joined as player"), strings.Contains(l, "Connected to:"):
		s.out.Joined = true
	case strings.Contains(l, "unexpected save state size"):
		s.out.Mismatch = true
	case strings.Contains(l, "[ERROR]") && strings.Contains(l, "etplay"):
		if _, msg, ok := strings.Cut(l, "[Netplay]"); ok {
			s.out.Reason = strings.TrimSpace(msg)
		}
	}
}

// Run returns when the game has been quit. The display must be free.
func (r *Runtime) Run(s Session, log io.Writer) (Outcome, error) {
	core := r.files()[s.Core]
	if core == "" {
		return Outcome{}, fmt.Errorf("no such core: %s", s.Core)
	}
	// muOS kills whatever has "retroarch" on its command line, so neither this
	// folder nor the script may be called that.
	dir, err := os.MkdirTemp("", "play-")
	if err != nil {
		return Outcome{}, err
	}
	defer os.RemoveAll(dir)
	native := r.Script == ""
	cfg := filepath.Join(dir, "play.cfg")
	if err := os.WriteFile(cfg, []byte(settings(dir, native, cmp.Or(r.Delay, DefaultDelay))), 0o644); err != nil {
		return Outcome{}, err
	}
	var cmd *exec.Cmd
	if native {
		if r.Exe == "" {
			return Outcome{}, errors.New("RetroArch was not found")
		}
		args := append([]string{"-v", "-L", core}, s.args()...)
		cmd = exec.Command(r.Exe, append(args, "--appendconfig="+cfg, s.ROM)...)
		cmd.Dir = filepath.Dir(r.Exe)
	} else {
		script := filepath.Join(dir, "run.sh")
		if err := os.WriteFile(script, []byte(r.Script), 0o755); err != nil {
			return Outcome{}, err
		}
		cmd = exec.Command("sh", append([]string{script}, s.args()...)...)
		cmd.Env = append(os.Environ(), "PLAY_DIR="+dir, "PLAY_CONFIG="+cfg, "PLAY_CORE="+core, "PLAY_ROM="+s.ROM, "PLAY_FOLDER="+s.Folder)
	}
	var sc scanner
	both := io.MultiWriter(lenient{log}, &sc)
	cmd.Stdout, cmd.Stderr = both, both
	err = cmd.Run()
	if native {
		sc.readLogs(dir)
	}
	return sc.out, err
}

// lenient passes on what it can: a program with a window may have no output to
// write to, and that must not stop the copy that reads the log.
type lenient struct{ w io.Writer }

func (l lenient) Write(p []byte) (int, error) {
	if l.w != nil {
		l.w.Write(p)
	}
	return len(p), nil
}

// readLogs reads the log files RetroArch wrote into dir.
func (s *scanner) readLogs(dir string) {
	files, _ := filepath.Glob(filepath.Join(dir, "*.log"))
	for _, f := range files {
		if data, err := os.ReadFile(f); err == nil {
			s.Write(data)
			s.Write([]byte("\n"))
		}
	}
}

func (r *Runtime) CanWake() bool { return r != nil && r.Wake != "" }

// Open starts PixelBeam in place of the menu of the device, where appDir holds
// its launcher. It does not wait for it.
func (r *Runtime) Open(appDir string) error {
	if !r.CanWake() {
		return ErrBusy
	}
	cmd := exec.Command("sh", "-c", r.Wake)
	cmd.Env = append(os.Environ(), "PLAY_APPDIR="+appDir)
	err := cmd.Run()
	var x *exec.ExitError
	if errors.As(err, &x) && x.ExitCode() == 3 {
		return ErrBusy
	}
	return err
}
