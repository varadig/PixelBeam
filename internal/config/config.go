// Package config reads config.json.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

type Config struct {
	DeviceName      string            `json:"deviceName"`
	Lang            string            `json:"lang"`
	OSProfile       string            `json:"osProfile"`
	DeviceProfile   string            `json:"deviceProfile"`
	RomRoots        []string          `json:"romRoots"`
	SystemOverrides map[string]string `json:"systemOverrides"`
	RequirePin      bool              `json:"requirePin"`
	Verify          bool              `json:"verify"`
	SavesWithGames  bool              `json:"savesWithGames"`
	Bluetooth       bool              `json:"bluetooth"`
	PlayDelay       int               `json:"playDelay"`   // frames of input delay when playing together; 0: the default
	RetroArch       string            `json:"retroarch"`   // folder of RetroArch, where it is not found by itself (Windows)
	Background      bool              `json:"background"` // take invitations to play when the interface is closed
	BluetoothPeers  []string          `json:"bluetoothPeers"` // found earlier
	SavedPeers      []SavedPeer       `json:"savedPeers"`     // added by address
	AcceptOffers    string            `json:"acceptOffers"`   // ask, always, never
	Rotation        int               `json:"rotation"`
	Keymap          string            `json:"keymap"`
	CustomKeymap    map[string]int    `json:"customKeymap"`
	HTTPPort        int               `json:"httpPort"`
	DiscoveryPort   int               `json:"discoveryPort"`
}

// SavedPeer is found again by its address: beacons do not cross subnets.
type SavedPeer struct {
	Addr string `json:"addr"`
	ID   string `json:"id"`
}

func Default() Config {
	return Config{
		Lang: "en", AcceptOffers: "ask", OSProfile: "auto", DeviceProfile: "auto", Keymap: "auto",
		RomRoots: []string{}, SystemOverrides: map[string]string{}, CustomKeymap: map[string]int{},
		HTTPPort: 47801, DiscoveryPort: 47800,
	}
}

// Load returns the defaults for every key the file does not set; found is false
// if there is no file. On a broken file the plain defaults are returned.
func Load(dir string) (c Config, found bool, err error) {
	data, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return Default(), false, nil
	}
	if err != nil {
		return Default(), false, err
	}
	c = Default()
	if err := json.Unmarshal(data, &c); err != nil {
		return Default(), true, fmt.Errorf("config.json: %w", err)
	}
	return c, true, nil
}

func Save(dir string, c Config) error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "config.json"), append(data, '\n'), 0o644)
}
