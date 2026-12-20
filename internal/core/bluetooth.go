package core

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"

	"pixelbeam/internal/bt"
)

func (c *Core) HasBluetooth() bool { return bt.Supported() }

// startBluetooth makes the device visible and serves on RFCOMM.
func (c *Core) startBluetooth() error {
	c.btLock.Lock()
	defer c.btLock.Unlock()
	if c.btListener != nil || c.http == nil {
		return nil
	}
	before, err := bluetoothOn()
	if err != nil {
		return fmt.Errorf("cannot turn Bluetooth on: %w", err)
	}
	ln, err := bt.Listen()
	if err != nil {
		bluetoothRestore(before)
		return err
	}
	c.btListener, c.btBefore = ln, before
	// Serve returns once the listener is closed.
	go func(s interface{ Serve(net.Listener) error }) { s.Serve(ln) }(c.http)
	return nil
}

func (c *Core) stopBluetooth() {
	c.btLock.Lock()
	defer c.btLock.Unlock()
	if c.btListener == nil {
		return
	}
	c.btListener.Close()
	c.btListener = nil
	bluetoothRestore(c.btBefore)
}

// Close undoes what would outlive the process.
func (c *Core) Close() { c.stopBluetooth() }

// SearchBluetooth turns Bluetooth on and adds the PixelBeam devices nearby. It
// returns how many it found.
func (c *Core) SearchBluetooth(ctx context.Context) (int, error) {
	if !c.Config().Bluetooth {
		if err := c.SetBluetooth(true); err != nil {
			return 0, err
		}
	} else if err := c.startBluetooth(); err != nil {
		return 0, err
	}
	hosts, err := bt.Scan()
	if err != nil {
		return 0, err
	}
	// The inquiry does not catch every device every time.
	known := c.Config().BluetoothPeers
	for _, host := range known {
		if !slices.Contains(hosts, host) {
			hosts = append(hosts, host)
		}
	}
	found := 0
	for _, host := range hosts {
		if _, err := c.AddPeer(ctx, host); err != nil {
			fmt.Fprintln(os.Stderr, "Bluetooth search:", err)
			continue
		}
		found++
		if !slices.Contains(known, host) {
			known = append(slices.Clip(known), host)
			if err := c.SetConfig(func(cfg *Config) { cfg.BluetoothPeers = known }); err != nil {
				return found, err
			}
		}
	}
	return found, nil
}

// SetBluetooth switches and saves the setting.
func (c *Core) SetBluetooth(on bool) error {
	if on {
		if err := c.startBluetooth(); err != nil {
			return err
		}
	} else {
		c.stopBluetooth()
	}
	return c.SetConfig(func(cfg *Config) { cfg.Bluetooth = on })
}

// RetroPie runs us as an ordinary user with passwordless sudo, so the settings
// that need root are changed by a second copy of the program.
func bluetoothOn() (uint32, error) {
	before, err := bt.Enable()
	if !errors.Is(err, os.ErrPermission) {
		return before, err
	}
	out, err := elevated("on")
	if err != nil {
		return 0, err
	}
	n, err := strconv.ParseUint(strings.TrimSpace(out), 10, 32)
	return uint32(n), err
}

func bluetoothRestore(before uint32) {
	if err := bt.Restore(before); errors.Is(err, os.ErrPermission) {
		elevated(strconv.FormatUint(uint64(before), 10))
	}
}

func elevated(arg string) (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	out, err := exec.Command("sudo", "-n", self, "--bluetooth", arg).Output()
	if err != nil {
		return "", fmt.Errorf("sudo: %w", err)
	}
	return string(out), nil
}
