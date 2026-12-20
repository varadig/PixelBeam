// Command pixelbeam-server shares the ROM folders of a headless Linux machine,
// set up through a web page.
package main

import (
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"pixelbeam/internal/config"
	"pixelbeam/internal/core"
	"pixelbeam/internal/detect"
	"pixelbeam/internal/platform"
	"pixelbeam/internal/profiles"
)

var version = "dev"

func main() {
	data := flag.String("data", "", "data directory (default /etc/pixelbeam-server, as a user ~/.config/pixelbeam-server)")
	web := flag.String("web", ":47802", "address of the web interface")
	port := flag.Int("port", 0, "HTTP port (default: config.json)")
	discoveryPort := flag.Int("discovery-port", 0, "discovery UDP port (default: config.json)")
	flag.Parse()
	// Old NAS boxes have 64 MB of memory: trade processor time for it.
	debug.SetGCPercent(50)
	if err := run(*data, *web, *port, *discoveryPort); err != nil {
		fmt.Fprintln(os.Stderr, "pixelbeam-server:", err)
		os.Exit(1)
	}
}

func dataDir() (string, error) {
	if os.Geteuid() == 0 {
		return "/etc/pixelbeam-server", nil
	}
	dir, err := os.UserConfigDir()
	return filepath.Join(dir, "pixelbeam-server"), err
}

func run(dir, webAddr string, port, discoveryPort int) (err error) {
	if dir == "" {
		if dir, err = dataDir(); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	cfg, found, err := config.Load(dir)
	if err != nil {
		return err
	}
	name, _ := os.Hostname()
	if !found {
		cfg.DeviceName = name
		if err := config.Save(dir, cfg); err != nil {
			return err
		}
	}
	password, err := adminPassword(dir)
	if err != nil {
		return err
	}

	p := &platform.Platform{
		OS:     profiles.Builtin().OS["generic-linux"],
		Device: profiles.Device{ID: "server", Name: name},
		Facts:  detect.Collect(), Config: cfg, DataDir: dir,
	}
	c, err := core.New(p, core.Options{Version: version, HTTPPort: port, DiscoveryPort: discoveryPort})
	if err != nil {
		return err
	}
	defer c.Close()

	a, err := newAdmin(c, dir, password)
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", webAddr)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	failed := c.Start(ctx)
	hs := &http.Server{Handler: a.handler(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: time.Minute}
	webFailed := make(chan error, 1)
	go func() { webFailed <- hs.Serve(ln) }()
	defer hs.Close()
	go a.run(ctx)

	httpPort, _ := c.Ports()
	fmt.Printf("%s: sharing on :%d, web interface on %s, data in %s\n", c.Name(), httpPort, ln.Addr(), dir)
	select {
	case <-ctx.Done():
		return nil
	case err = <-failed:
	case err = <-webFailed:
	}
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// adminPassword is generated once: the web page can share any folder, so it is
// never open without one.
func adminPassword(dir string) (string, error) {
	file := filepath.Join(dir, "password")
	data, err := os.ReadFile(file)
	if s := strings.TrimSpace(string(data)); err == nil && s != "" {
		return s, nil
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	s := strings.ToLower(rand.Text())[:10]
	return s, os.WriteFile(file, []byte(s+"\n"), 0o600)
}
