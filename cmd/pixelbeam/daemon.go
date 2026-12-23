//go:build !windows

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"pixelbeam/internal/core"
	"pixelbeam/internal/netplay"
	"pixelbeam/internal/platform"
	"pixelbeam/internal/server"
)

// While the interface is open it holds the ports, so the service steps aside
// for it and is started again when the interface quits. The name keeps the
// launchers of the handhelds, which stop programs by name, from taking it for
// the interface.
const daemonName = "beamd"

func pidFile(dataDir string) string { return filepath.Join(dataDir, "daemon.pid") }

// daemonPID is 0 if no service is running.
func daemonPID(dataDir string) int {
	data, err := os.ReadFile(pidFile(dataDir))
	if err != nil {
		return 0
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 0 || syscall.Kill(pid, 0) != nil {
		return 0
	}
	// The number may belong to something else by now.
	if cmdline, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid)); err == nil && !strings.Contains(string(cmdline), "--daemon") {
		return 0
	}
	return pid
}

func realExe() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(exe)
}

func runDaemon(w io.Writer, p *platform.Platform, f flags) error {
	rt := netplay.ForOS(p.OS.ID)
	if !rt.CanWake() {
		return errors.New("the background service is not available on this system")
	}
	if pid := daemonPID(p.DataDir); pid != 0 {
		return fmt.Errorf("already running (pid %d)", pid)
	}
	exe, err := realExe()
	if err != nil {
		return err
	}
	var c *core.Core
	o := coreOptions(f)
	o.Play = rt
	// Another program shows the question: the interface, opened for it. A game
	// that is running is not interrupted.
	o.OnInvite = func(inv core.Invitation) error {
		if err := c.SaveInvite(inv); err != nil {
			return err
		}
		if err := rt.Open(filepath.Dir(exe)); err != nil {
			c.DropInvite()
			if errors.Is(err, netplay.ErrBusy) {
				return server.ErrBusy
			}
			return err
		}
		return nil
	}
	if c, err = core.New(p, o); err != nil {
		return err
	}
	if err := os.WriteFile(pidFile(p.DataDir), []byte(strconv.Itoa(os.Getpid())+"\n"), 0o644); err != nil {
		return err
	}
	defer os.Remove(pidFile(p.DataDir))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	failed := c.Start(ctx)
	defer c.Close()
	fmt.Fprintf(w, "%s: background service, %d games\n", c.Name(), len(c.Local()))
	select {
	case <-ctx.Done():
		return nil
	case err := <-failed:
		return err
	}
}

// startDaemon starts the service if it is switched on and not running yet.
func startDaemon(p *platform.Platform, f flags) error {
	if !p.Config.Background || !netplay.ForOS(p.OS.ID).CanWake() || daemonPID(p.DataDir) != 0 {
		return nil
	}
	exe, err := realExe()
	if err != nil {
		return err
	}
	args := []string{daemonName, "--daemon"}
	if f.dataDir != "" {
		args = append(args, "--data", f.dataDir)
	}
	log, err := os.OpenFile(filepath.Join(p.DataDir, "daemon.log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	defer log.Close()
	cmd := exec.Command(exe)
	cmd.Args = args
	cmd.Stdout, cmd.Stderr = log, log
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// stopDaemon reports whether there was a service to stop.
func stopDaemon(dataDir string) bool {
	pid := daemonPID(dataDir)
	if pid == 0 {
		return false
	}
	syscall.Kill(pid, syscall.SIGTERM)
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end) && daemonPID(dataDir) == pid; time.Sleep(50 * time.Millisecond) {
	}
	if daemonPID(dataDir) == pid {
		syscall.Kill(pid, syscall.SIGKILL)
	}
	os.Remove(pidFile(dataDir))
	return true
}

// setBoot makes the device start the service when it is switched on, or not.
func setBoot(p *platform.Platform, on bool) error {
	exe, err := realExe()
	if err != nil {
		return err
	}
	switch p.OS.ID {
	case "muos":
		// muOS runs the scripts of its init folder at boot, if "User Init" is on.
		file := filepath.Join(p.DataDir, "..", "..", "..", "init", "PixelBeam.sh")
		if !on {
			if err := os.Remove(file); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			return nil
		}
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			return err
		}
		return os.WriteFile(file, []byte("#!/bin/sh\n\""+exe+"\" --daemon-start\n"), 0o755)
	case "retropie":
		const file = "/opt/retropie/configs/all/autostart.sh"
		old, err := os.ReadFile(file)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return os.WriteFile(file, []byte(withStart(string(old), `"`+exe+`" --daemon-start`, on)), 0o755)
	}
	return nil
}
