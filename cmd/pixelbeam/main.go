// Command pixelbeam shares ROMs between retro handhelds.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"pixelbeam/internal/bt"
	"pixelbeam/internal/config"
	"pixelbeam/internal/detect"
	"pixelbeam/internal/platform"
	"pixelbeam/internal/profiles"
)

type flags struct {
	serve                                      bool
	httpPort, discoveryPort                    int
	screenshot                                 string
	inputTest, fullscreen                      bool
	peer, get, pin, gameID, bluetooth          string
	detect, scan, json                         bool
	daemon, daemonStart, daemonStop            bool
	os, device, facts, platform, roms, dataDir string
}

func main() {
	var f flags
	flag.BoolVar(&f.detect, "detect", false, "detection report")
	flag.BoolVar(&f.scan, "scan", false, "list the ROM library")
	flag.BoolVar(&f.json, "json", false, "JSON output (--detect: raw facts)")
	flag.StringVar(&f.os, "os", "", "force an OS profile")
	flag.StringVar(&f.device, "device", "", "force a device profile")
	flag.StringVar(&f.facts, "facts", "", "read the facts from a file (testing)")
	flag.StringVar(&f.platform, "platform", "", `"sim": simulator profile`)
	flag.StringVar(&f.roms, "roms", "", "ROM root(s)")
	flag.StringVar(&f.dataDir, "data", "", "data directory (config.json, profiles/)")
	flag.BoolVar(&f.daemon, "daemon", false, "run the background service, which takes invitations to play")
	flag.BoolVar(&f.daemonStart, "daemon-start", false, "start the background service, if it is switched on")
	flag.BoolVar(&f.daemonStop, "daemon-stop", false, "stop the background service")
	flag.BoolVar(&f.serve, "serve", false, "share and discover without the interface")
	flag.IntVar(&f.httpPort, "port", 0, "HTTP port (default: config.json)")
	flag.IntVar(&f.discoveryPort, "discovery-port", 0, "discovery UDP port (default: config.json)")
	flag.StringVar(&f.peer, "peer", "", "add a device by IP (or IP:port)")
	flag.StringVar(&f.get, "get", "", "download: --get <IP[:port]> [game id]; lists the games without an id")
	flag.StringVar(&f.pin, "pin", "", "PIN of the other device")
	flag.StringVar(&f.screenshot, "screenshot", "", "simulator: save the screen to a PNG after 3 s and quit")
	flag.BoolVar(&f.fullscreen, "fullscreen", false, "windowed interface: start full screen")
	flag.BoolVar(&f.inputTest, "input-test", false, "print the raw input events for 30 s")
	flag.StringVar(&f.bluetooth, "bluetooth", "", `internal, needs root: "on", or the settings to restore`)
	flag.Parse()
	f.gameID = flag.Arg(0)

	if err := run(f, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "pixelbeam:", err)
		os.Exit(1)
	}
}

func run(f flags, w io.Writer) error {
	if f.bluetooth != "" {
		return bluetooth(w, f.bluetooth)
	}
	if f.inputTest {
		return detect.InputTest(w, 30*time.Second)
	}
	gui := !f.detect && !f.scan && !f.serve && f.get == "" && !f.daemon && !f.daemonStart && !f.daemonStop
	if gui {
		if err := prepareUI(&f); err != nil {
			return err
		}
	}
	facts, err := loadFacts(f.facts)
	if err != nil {
		return err
	}
	if f.detect && f.json {
		return writeJSON(w, facts)
	}
	p, err := resolve(f, facts)
	if err != nil {
		return err
	}
	if f.detect {
		report(w, p)
	}
	if f.scan {
		return scan(w, p, f.json)
	}
	switch {
	case f.daemonStop:
		if stopDaemon(p.DataDir) {
			fmt.Fprintln(w, "stopped; it starts again with the device, or when PixelBeam closes, unless you switch it off in the menu")
		} else {
			fmt.Fprintln(w, "not running")
		}
		return nil
	case f.daemonStart:
		return startDaemon(p, f)
	case f.daemon:
		return runDaemon(w, p, f)
	}
	if gui {
		// The service holds the ports the interface needs.
		stopDaemon(p.DataDir)
		err := runUI(p, f)
		// The menu may have switched the service on or off meanwhile.
		if cfg, _, e := config.Load(p.DataDir); e == nil {
			p.Config.Background = cfg.Background
		}
		if e := startDaemon(p, f); e != nil {
			fmt.Fprintln(os.Stderr, "background service:", e)
		}
		return err
	}
	if f.get != "" {
		return get(w, p, f)
	}
	if f.serve {
		return serve(w, p, f)
	}
	return nil
}

func bluetooth(w io.Writer, arg string) error {
	if arg == "on" {
		before, err := bt.Enable()
		if err == nil {
			fmt.Fprintln(w, before)
		}
		return err
	}
	before, err := strconv.ParseUint(arg, 10, 32)
	if err != nil {
		return err
	}
	return bt.Restore(uint32(before))
}

func loadFacts(file string) (*detect.Facts, error) {
	if file == "" {
		return detect.Collect(), nil
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var facts detect.Facts
	if err := json.Unmarshal(data, &facts); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return &facts, nil
}

// resolve runs twice: the data directory, which holds config.json and the
// external profiles, is only known once an OS profile has been picked.
func resolve(f flags, facts *detect.Facts) (*platform.Platform, error) {
	o := platform.Options{
		Set: profiles.Builtin(), Facts: facts, Live: f.facts == "",
		Config: config.Default(), OS: f.os, Device: f.device,
	}
	switch f.platform {
	case "":
	case "sim":
		o.OS, o.Device = "sim", "sim"
	default:
		return nil, fmt.Errorf("unknown --platform: %q", f.platform)
	}
	if f.roms != "" {
		o.Roms = filepath.SplitList(f.roms)
	}

	dataDir := f.dataDir
	if dataDir == "" {
		first := o
		first.OS, first.Device = "", ""
		if f.platform == "sim" {
			first.OS, first.Device = o.OS, o.Device
		}
		p, err := platform.Resolve(first)
		if err != nil {
			return nil, err
		}
		dataDir = p.DataDir
	}

	var warnings []string
	// With facts from a file the data directory belongs to another machine.
	if f.facts == "" || f.dataDir != "" {
		o.Set.LoadExternal(filepath.Join(dataDir, "profiles"))
		cfg, found, err := config.Load(dataDir)
		if err != nil {
			warnings = append(warnings, err.Error())
		}
		o.Config = cfg
		// Only on a recognised device, so a PC run leaves no files behind.
		if !found && err == nil && facts.Paths["/opt/retropie"] != facts.Paths["/opt/muos"] && f.facts == "" {
			if err := config.Save(dataDir, cfg); err != nil {
				warnings = append(warnings, "cannot create config.json: "+err.Error())
			}
		}
	}

	p, err := platform.Resolve(o)
	if err != nil {
		return nil, err
	}
	p.DataDir = dataDir
	p.Warnings = append(p.Warnings, warnings...)
	return p, nil
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
