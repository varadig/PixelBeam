// Package core runs the parts every front end needs: the library, the server,
// the discovery and the download queue.
package core

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"pixelbeam/internal/bt"
	"pixelbeam/internal/config"
	"pixelbeam/internal/detect"
	"pixelbeam/internal/discovery"
	"pixelbeam/internal/disk"
	"pixelbeam/internal/library"
	"pixelbeam/internal/netplay"
	"pixelbeam/internal/platform"
	"pixelbeam/internal/saves"
	"pixelbeam/internal/server"
	"pixelbeam/internal/transfer"
)

var ErrPIN = errors.New("the other device asks for a PIN")

const reconnectInterval = 10 * time.Second

type Config = config.Config

type Options struct {
	Version       string
	HTTPPort      int // 0: from the config
	DiscoveryPort int
	Decide        func(context.Context, transfer.Conflict) transfer.Decision
	// Accept asks the user about games another device wants to send; nil
	// declines unless the config accepts them all.
	Accept func(ctx context.Context, from string, games []library.Game, withSaves bool) bool
	// AcceptSaves is the same for saves, which replace ours.
	AcceptSaves func(ctx context.Context, from string, sets []saves.Set) bool
	// Play is nil where playing together is not possible.
	Play *netplay.Runtime
	// OnInvite is told of an invitation to play. It returns once the user is
	// being asked, and server.ErrBusy if that is not possible now.
	OnInvite func(Invitation) error
	// Background is called when the background service is switched.
	Background func(on bool) error
}

type Core struct {
	Platform *platform.Platform
	Peers    *discovery.Registry
	Queue    *transfer.Queue
	Warnings []string

	id     string
	o      Options
	server *server.Server
	ln     net.Listener
	rescan sync.Mutex
	saving sync.Mutex   // one batch of saves is written at a time
	http   *http.Server // set by Start

	btLock     sync.Mutex
	btListener net.Listener
	btBefore   uint32

	mu        sync.Mutex
	trusted   map[string]bool // senders accepted since the start
	waits     map[string]chan bool // invitations sent, by token
	cfg       config.Config
	local     []library.Game
	roots     []string // downloads go here
	shares    []library.Share
	store     *string // nil: saves stay with the games
	status    SaveStatus
	copyStart time.Time
	copied    int64
	pushed    map[string]server.SaveResult
	copies    int // batches of saves being copied
	reports   []library.ShareReport
	pin       string
	ctx       context.Context
}

// New scans the library and binds the HTTP port.
func New(p *platform.Platform, o Options) (*Core, error) {
	cfg := p.Config
	if o.HTTPPort != 0 {
		cfg.HTTPPort = o.HTTPPort
	}
	if o.DiscoveryPort != 0 {
		cfg.DiscoveryPort = o.DiscoveryPort
	}
	c := &Core{Platform: p, cfg: cfg, o: o, ctx: context.Background(), trusted: map[string]bool{}, waits: map[string]chan bool{}, roots: p.RomRoots}
	var err error
	if c.id, err = deviceID(p.DataDir); err != nil {
		return nil, err
	}
	c.Peers = discovery.NewRegistry(c.id, nil)
	bt.Install()

	info := server.Info{
		ID: c.id, Name: c.Name(), Version: o.Version,
		OS: server.OSInfo{ID: p.OS.ID, Name: p.OS.Name, Version: p.Facts.OSRelease["VERSION_ID"]},
		Device: server.DeviceInfo{
			ID: p.Device.ID, Name: p.Device.Name, Arch: p.Facts.Arch(),
			Display: server.Display{Width: p.Device.Display.Width, Height: p.Device.Display.Height},
		},
	}
	c.server = server.New(info, p.RomRoots, "", c.FreeBytes)
	c.server.OnOffer = c.onOffer
	c.server.OnSaves, c.server.Saves = c.onSaves, c.saveBox
	c.server.OnSaveSent = c.saveSent
	c.server.Pushes = pushes{c}
	if o.Play != nil {
		c.server.Play = playing{c}
	}
	if cfg.RequirePin {
		if err := c.newPIN(); err != nil {
			return nil, err
		}
	}

	c.Queue = transfer.New(transfer.Options{
		Free: disk.Free,
		Target: func(system string) (string, string, error) {
			return transfer.Layout{
				Roots: c.romRoots(), Folders: p.OS.SystemFolders, Overrides: c.Config().SystemOverrides,
				Local: c.Local(), MuOS: p.OS.ID == "muos",
			}.Target(system)
		},
		Verify: func() bool { return c.Config().Verify },
		Decide: func(x transfer.Conflict) transfer.Decision {
			if o.Decide == nil {
				return transfer.Skip
			}
			return o.Decide(c.context(), x)
		},
	})

	if c.ln, err = net.Listen("tcp", fmt.Sprintf(":%d", cfg.HTTPPort)); err != nil {
		return nil, err
	}
	c.Rescan()
	return c, nil
}

func (c *Core) env() detect.Env { return detect.Env{Facts: c.Platform.Facts, Live: true} }

func (c *Core) context() context.Context {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ctx
}

// Addr is the local address of the HTTP server.
func (c *Core) Addr() string {
	return fmt.Sprintf("127.0.0.1:%d", c.ln.Addr().(*net.TCPAddr).Port)
}

// Start serves until ctx is done; a fatal error arrives on the channel.
func (c *Core) Start(ctx context.Context) <-chan error {
	c.mu.Lock()
	c.ctx = ctx
	c.mu.Unlock()
	failed := make(chan error, 2)

	// No write timeout: a large disc image takes many minutes.
	hs := &http.Server{Handler: c.server.Handler(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: time.Minute, Protocols: bt.Protocols()}
	c.btLock.Lock()
	c.http = hs
	c.btLock.Unlock()
	if c.Config().Bluetooth {
		if err := c.startBluetooth(); err != nil {
			c.mu.Lock()
			c.Warnings = append(c.Warnings, err.Error())
			c.Platform.Warnings = append(c.Platform.Warnings, err.Error())
			c.mu.Unlock()
		}
	}
	go func() {
		if err := hs.Serve(c.ln); !errors.Is(err, http.ErrServerClosed) {
			failed <- err
		}
	}()
	go func() {
		<-ctx.Done()
		c.stopBluetooth()
		hs.Close()
	}()
	go func() {
		if err := discovery.Run(ctx, c.cfg.DiscoveryPort, c.beacon, c.Peers); err != nil {
			failed <- fmt.Errorf("discovery: %w", err)
		}
	}()
	for _, s := range c.Config().SavedPeers {
		go c.reconnect(ctx, s.Addr)
	}
	go c.Queue.Run(ctx)
	go c.watchQueue(ctx)
	return failed
}

// watchQueue rescans after each finished download, so that the game shows up as
// ours and is shared onwards.
func (c *Core) watchQueue(ctx context.Context) {
	done := map[int]bool{}
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		changed := false
		var saved []transfer.Item
		for _, it := range c.Queue.Items() {
			if it.State == transfer.Done && !done[it.ID] {
				done[it.ID], changed = true, true
				if it.Source().Saves && !it.Renamed {
					saved = append(saved, it)
					c.Queue.SetSaveNote(it.ID, transfer.SavesCopying)
				}
			}
		}
		if changed {
			c.Rescan()
		}
		for _, it := range saved {
			c.Queue.SetSaveNote(it.ID, c.gameSaves(ctx, it.Source(), it.Game))
		}
	}
}

func (c *Core) Rescan() {
	c.rescan.Lock()
	defer c.rescan.Unlock()
	p := c.Platform
	o := library.Options{Folders: p.OS.SystemFolders, Extensions: p.Extensions}
	c.mu.Lock()
	roots, shares := c.roots, c.shares
	c.mu.Unlock()
	var games []library.Game
	var problems []string
	var reports []library.ShareReport
	if shares == nil {
		games, problems = library.Scan(roots, o)
	} else {
		games, reports, problems = library.ScanShares(shares, o)
	}
	c.server.SetGames(games)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.local, c.Warnings, c.reports = games, problems, reports
}

// SetShares replaces the ROM roots with a list of shared folders. Games sent by
// other devices are accepted without asking into incoming, or declined if it is
// empty. It does not rescan.
func (c *Core) SetShares(shares []library.Share, incoming string) {
	all := append([]library.Share{}, shares...)
	var roots []string
	c.mu.Lock()
	c.cfg.AcceptOffers = "never"
	if incoming != "" {
		roots = []string{incoming}
		all = append(all, library.Share{Path: incoming})
		c.cfg.AcceptOffers = "always"
	}
	c.roots, c.shares = roots, all
	c.mu.Unlock()
	dirs := make([]string, len(all))
	for i, s := range all {
		dirs[i] = s.Path
	}
	c.server.SetRoots(dirs)
}

func (c *Core) romRoots() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.roots
}

// Reports are per shared folder, in the order of SetShares, from the last scan.
func (c *Core) Reports() []library.ShareReport {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.reports
}

// Problems are those of the last scan.
func (c *Core) Problems() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.Warnings
}

func (c *Core) Local() []library.Game {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.local
}

func (c *Core) Config() config.Config {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cfg
}

// SetConfig changes and saves the settings. The ports apply after a restart.
func (c *Core) SetConfig(change func(*config.Config)) error {
	c.mu.Lock()
	before, background := c.cfg.RequirePin, c.cfg.Background
	change(&c.cfg)
	cfg := c.cfg
	c.mu.Unlock()
	if cfg.RequirePin != before {
		if cfg.RequirePin {
			if err := c.newPIN(); err != nil {
				return err
			}
		} else {
			c.setPIN("")
		}
	}
	c.server.SetName(c.Name())
	// Ports forced on the command line are not written back.
	if c.o.HTTPPort != 0 {
		cfg.HTTPPort = c.Platform.Config.HTTPPort
	}
	if c.o.DiscoveryPort != 0 {
		cfg.DiscoveryPort = c.Platform.Config.DiscoveryPort
	}
	if err := config.Save(c.Platform.DataDir, cfg); err != nil {
		return err
	}
	if cfg.Background != background && c.o.Background != nil {
		return c.o.Background(cfg.Background)
	}
	return nil
}

func (c *Core) Name() string {
	if name := c.Config().DeviceName; name != "" {
		return name
	}
	return c.Platform.Device.Name
}

func (c *Core) newPIN() error {
	n, err := rand.Int(rand.Reader, big.NewInt(10000))
	if err != nil {
		return err
	}
	c.setPIN(fmt.Sprintf("%04d", n))
	return nil
}

func (c *Core) setPIN(pin string) {
	c.mu.Lock()
	c.pin = pin
	c.mu.Unlock()
	c.server.SetPIN(pin)
}

// PIN is empty when the PIN mode is off.
func (c *Core) PIN() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.pin
}

// Ports: the HTTP one is where we actually listen, not what the config asks for.
func (c *Core) Ports() (http, discoveryPort int) {
	return c.ln.Addr().(*net.TCPAddr).Port, c.Config().DiscoveryPort
}

func (c *Core) FreeBytes() uint64 {
	roots := c.romRoots()
	if len(roots) == 0 {
		return 0
	}
	free, _ := disk.Free(roots[0])
	return free
}

func (c *Core) beacon() discovery.Beacon {
	port, _ := c.Ports()
	return discovery.Beacon{
		ID: c.id, Name: c.Name(), OS: c.Platform.OS.ID, Device: c.Platform.Device.ID,
		Port: port, Games: len(c.Local()),
	}
}

func (c *Core) AddPeer(ctx context.Context, addr string) (discovery.Peer, error) {
	port, _ := c.Ports()
	p, err := c.Peers.AddManual(ctx, addr, port)
	// Bluetooth devices are kept in BluetoothPeers.
	if err != nil || bt.Is(addr) {
		return p, err
	}
	if err := c.savePeer(config.SavedPeer{Addr: addr, ID: p.ID}); err != nil {
		return p, fmt.Errorf("cannot save the address: %w", err)
	}
	return p, nil
}

// savePeer replaces what was known about the same address or device.
func (c *Core) savePeer(s config.SavedPeer) error {
	if slices.Contains(c.Config().SavedPeers, s) {
		return nil
	}
	return c.SetConfig(func(cfg *Config) {
		old := slices.DeleteFunc(slices.Clone(cfg.SavedPeers), func(x config.SavedPeer) bool {
			return x.Addr == s.Addr || x.ID == s.ID
		})
		cfg.SavedPeers = append(old, s)
	})
}

// reconnect tries until the saved device answers; it may be switched on later.
func (c *Core) reconnect(ctx context.Context, addr string) {
	port, _ := c.Ports()
	for {
		if _, err := c.Peers.AddManual(ctx, addr, port); err == nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(reconnectInterval):
		}
	}
}

// RemoteGames fetches a peer's whole library.
func (c *Core) RemoteGames(ctx context.Context, src transfer.Source) ([]library.Game, error) {
	return RemoteGames(ctx, src)
}

func RemoteGames(ctx context.Context, src transfer.Source) ([]library.Game, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, src.URL+"/api/library", nil)
	if err != nil {
		return nil, err
	}
	if src.PIN != "" {
		req.Header.Set(server.PinHeader, src.PIN)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return nil, ErrPIN
	default:
		return nil, fmt.Errorf("%s: %s", src.URL, res.Status)
	}
	var games []library.Game
	if err := json.NewDecoder(res.Body).Decode(&games); err != nil {
		return nil, err
	}
	// The titles and file lists come from the other device: drop the unusable ones.
	return slices.DeleteFunc(games, func(g library.Game) bool { return len(g.Files) == 0 }), nil
}

// The methods below complete the front end's view of the core.
func (c *Core) PeerList() []discovery.Peer { return c.Peers.List() }

func (c *Core) Enqueue(src transfer.Source, g library.Game) {
	src.Saves = c.savesWithGames(false)
	c.Queue.Add(src, g)
}

func (c *Core) Items() []transfer.Item { return c.Queue.Items() }

func (c *Core) Retry(id int) { c.Queue.Retry(id) }

func (c *Core) Cancel(id int) { c.Queue.Cancel(id) }

func (c *Core) CancelAll() { c.Queue.CancelAll() }

func (c *Core) CancelUpload(peer, id string) { c.server.Cancel(peer, id) }

func (c *Core) Info() *platform.Platform { return c.Platform }

// Key identifies a game across devices, whose folder names differ.
func Key(g library.Game) string {
	name := strings.Map(func(r rune) rune {
		if strings.ContainsRune(`:*?"<>|`, r) {
			return '_'
		}
		return r
	}, path.Base(g.Files[0].Path))
	return fmt.Sprintf("%s|%s|%d", g.System, strings.ToLower(name), g.TotalSize)
}

// IPs lists the IPv4 addresses of the interfaces that are up.
func (c *Core) IPs() []string {
	var out []string
	ifaces, _ := net.Interfaces()
	for _, i := range ifaces {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && !n.IP.IsLinkLocalUnicast() {
				out = append(out, n.IP.String())
			}
		}
	}
	return out
}

// deviceID is stable across restarts, so peers recognise us.
func deviceID(dataDir string) (string, error) {
	file := filepath.Join(dataDir, "id")
	if data, err := os.ReadFile(file); err == nil && len(strings.TrimSpace(string(data))) > 0 {
		return strings.TrimSpace(string(data)), nil
	}
	b := make([]byte, 16)
	rand.Read(b)
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	s := hex.EncodeToString(b)
	id := s[:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:]
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return "", err
	}
	return id, os.WriteFile(file, []byte(id+"\n"), 0o644)
}
