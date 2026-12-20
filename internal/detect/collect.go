package detect

import (
	"bufio"
	"errors"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	maxContent  = 8 << 10
	maxEntries  = 200
	maxRomFiles = 20000
)

var characteristicPaths = []string{
	"/opt/retropie", "/opt/muos", "/mnt/mmc", "/mnt/mmc/MUOS", "/mnt/sdcard",
	"/mnt/union", "/userdata", "/storage",
}

// Facts files get copied into the project, so anything that may hold
// credentials is never read.
var (
	sensitivePath = regexp.MustCompile(`(?i)(network|bluetooth|wifi|ssid|passw|shadow|secret|token|account|credential|syncthing|tailscale|wireguard|\.pem$|\.key$|id_rsa|id_ed25519)`)
	sensitiveLine = regexp.MustCompile(`(?i)(passw|passphrase|psk|ssid|secret|token|api_?key)`)
	macAddress    = regexp.MustCompile(`(?:[0-9A-Fa-f]{2}:){5}[0-9A-Fa-f]{2}`)
)

type collector struct {
	root  string
	homes []string
	f     *Facts
}

// Collect never fails: whatever cannot be read is left empty and noted in Errors.
func Collect() *Facts {
	return collectFrom("")
}

func collectFrom(root string) *Facts {
	f := &Facts{
		Time:      time.Now().Format(time.RFC3339),
		GOARCH:    runtime.GOARCH,
		OSRelease: map[string]string{},
		CPUInfo:   map[string]string{},
		Paths:     map[string]bool{},
		Errors:    []string{},
	}
	c := &collector{root: root, f: f}
	c.homes = c.findHomes()
	if len(c.homes) > 0 && root == "" {
		f.Home = c.homes[0]
	}

	var err error
	if f.Hostname, err = os.Hostname(); err != nil {
		c.fail("hostname", err)
	}
	c.system()
	for _, p := range characteristicPaths {
		f.Paths[p] = c.exists(p)
	}
	c.processes()
	c.network()
	if root == "" {
		c.kernel()
		c.framebuffers()
		c.inputs()
	}
	c.mounts()
	c.retropie()
	c.muos()
	c.romRoots()
	return f
}

func (c *collector) p(s string) string {
	if c.root == "" {
		return s
	}
	return filepath.Join(c.root, filepath.FromSlash(s))
}

func (c *collector) fail(what string, err error) {
	c.f.Errors = append(c.f.Errors, what+": "+err.Error())
}

func (c *collector) exists(p string) bool {
	_, err := os.Stat(c.p(p))
	return err == nil
}

func (c *collector) read(p string) (string, bool) {
	file, err := os.Open(c.p(p))
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			c.fail(p, err)
		}
		return "", false
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 1<<20))
	if err != nil {
		c.fail(p, err)
		return "", false
	}
	return string(data), true
}

func (c *collector) findHomes() []string {
	var homes []string
	if h, err := os.UserHomeDir(); err == nil && c.root == "" {
		homes = append(homes, filepath.ToSlash(h))
	}
	entries, _ := os.ReadDir(c.p("/home"))
	for _, e := range entries {
		h := "/home/" + e.Name()
		if e.IsDir() && !slices.Contains(homes, h) {
			homes = append(homes, h)
		}
	}
	return homes
}

func (c *collector) system() {
	if s, ok := c.read("/etc/os-release"); ok {
		for _, line := range strings.Split(s, "\n") {
			if k, v, ok := strings.Cut(strings.TrimSpace(line), "="); ok {
				c.f.OSRelease[k] = strings.Trim(v, `"'`)
			}
		}
	}
	if s, ok := c.read("/proc/device-tree/model"); ok {
		c.f.DeviceTreeModel = strings.TrimRight(s, "\x00\n")
	}
	if s, ok := c.read("/proc/cpuinfo"); ok {
		for _, line := range strings.Split(s, "\n") {
			k, v, _ := strings.Cut(line, ":")
			switch k = strings.TrimSpace(k); k {
			case "Hardware", "Model", "Revision", "model name", "CPU architecture":
				c.f.CPUInfo[k] = strings.TrimSpace(v)
			}
		}
	}
	if s, ok := c.read("/proc/meminfo"); ok {
		for _, line := range strings.Split(s, "\n") {
			fields := strings.Fields(line)
			if len(fields) >= 2 && fields[0] == "MemTotal:" {
				c.f.MemTotalKB, _ = strconv.ParseUint(fields[1], 10, 64)
			}
		}
	}
}

func (c *collector) processes() {
	matches, _ := filepath.Glob(c.p("/proc") + "/[0-9]*/comm")
	for _, m := range matches {
		if data, err := os.ReadFile(m); err == nil {
			c.f.Processes = append(c.f.Processes, strings.TrimSpace(string(data)))
		}
	}
	slices.Sort(c.f.Processes)
	c.f.Processes = slices.Compact(c.f.Processes)
}

func (c *collector) network() {
	ifaces, err := net.Interfaces()
	if err != nil {
		c.fail("network", err)
		return
	}
	for _, i := range ifaces {
		n := Interface{Name: i.Name, Up: i.Flags&net.FlagUp != 0}
		addrs, err := i.Addrs()
		if err != nil {
			c.fail("network "+i.Name, err)
		}
		for _, a := range addrs {
			// IPv6 addresses can embed the MAC and may be globally routable.
			if ipn, ok := a.(*net.IPNet); ok && ipn.IP.To4() != nil {
				n.Addrs = append(n.Addrs, a.String())
			}
		}
		c.f.Network = append(c.f.Network, n)
	}
}

func (c *collector) mounts() {
	f, err := os.Open(c.p("/proc/mounts"))
	if err != nil {
		c.fail("/proc/mounts", err)
		return
	}
	defer f.Close()
	skip := []string{"proc", "sysfs", "cgroup", "cgroup2", "devpts", "debugfs", "tracefs", "securityfs", "pstore", "bpf", "configfs", "mqueue", "hugetlbfs", "fusectl"}
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 4 || slices.Contains(skip, fields[2]) {
			continue
		}
		m := Mount{Device: fields[0], Point: fields[1], FSType: fields[2], Options: fields[3]}
		// Network filesystems carry user names in their options.
		if strings.HasPrefix(m.FSType, "cifs") || strings.HasPrefix(m.FSType, "nfs") || strings.HasPrefix(m.FSType, "smb") {
			m.Device, m.Options = "(network)", ""
		}
		if m.TotalBytes, m.FreeBytes, err = diskSpace(c.p(m.Point)); err != nil {
			c.fail("statfs "+m.Point, err)
		}
		c.f.Mounts = append(c.f.Mounts, m)
	}
	if err := sc.Err(); err != nil {
		c.fail("/proc/mounts", err)
	}
}
