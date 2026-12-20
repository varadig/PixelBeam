// Package discovery finds the other instances on the local network.
package discovery

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"pixelbeam/internal/bt"
)

const (
	app        = "pixelbeam"
	proto      = 1
	maxMessage = 512
	Interval   = 2 * time.Second
	Expiry     = 7 * time.Second
)

type Beacon struct {
	App    string `json:"app"`
	V      int    `json:"v"`
	ID     string `json:"id"`
	Name   string `json:"name"`
	OS     string `json:"os"`
	Device string `json:"device"`
	Port   int    `json:"port"`
	Games  int    `json:"games"`
}

// Encode shortens the name if the message would be too long.
func (b Beacon) Encode() ([]byte, error) {
	b.App, b.V = app, proto
	for {
		data, err := json.Marshal(b)
		if err != nil || len(data) <= maxMessage {
			return data, err
		}
		if b.Name == "" {
			return nil, errors.New("beacon too long")
		}
		_, size := utf8.DecodeLastRuneInString(b.Name)
		b.Name = b.Name[:len(b.Name)-size]
	}
}

func Decode(data []byte) (Beacon, error) {
	var b Beacon
	if len(data) > maxMessage {
		return b, errors.New("beacon too long")
	}
	if err := json.Unmarshal(data, &b); err != nil {
		return b, err
	}
	if b.App != app || b.V != proto || b.ID == "" || b.Port < 1 || b.Port > 65535 {
		return b, errors.New("not a pixelbeam beacon")
	}
	return b, nil
}

type Peer struct {
	Beacon
	IP     string
	Manual bool // added by address; never expires
	seen   time.Time
	ipSeen time.Time
}

// Bluetooth reports whether the peer is reached over Bluetooth. The same device
// may be listed over the network too.
func (p Peer) Bluetooth() bool { return bt.Is(p.IP) }

func (p Peer) key() string {
	if p.Bluetooth() {
		return p.ID + " bt"
	}
	return p.ID
}

func (p Peer) URL() string { return "http://" + net.JoinHostPort(p.IP, strconv.Itoa(p.Port)) }

// Registry is the list of peers. Changed receives a value after any change.
type Registry struct {
	Changed chan struct{}
	self    string
	now     func() time.Time
	mu      sync.Mutex
	peers   map[string]Peer
}

// NewRegistry ignores the beacons of self. now may be nil.
func NewRegistry(self string, now func() time.Time) *Registry {
	if now == nil {
		now = time.Now
	}
	return &Registry{Changed: make(chan struct{}, 1), self: self, now: now, peers: map[string]Peer{}}
}

func (r *Registry) notify() {
	select {
	case r.Changed <- struct{}{}:
	default:
	}
}

func (r *Registry) Handle(data []byte, ip string) {
	b, err := Decode(data)
	if err != nil || b.ID == r.self {
		return
	}
	r.put(Peer{Beacon: b, IP: ip})
}

func (r *Registry) put(p Peer) {
	r.mu.Lock()
	defer r.mu.Unlock()
	old, known := r.peers[p.key()]
	p.Manual = p.Manual || old.Manual
	p.seen = r.now()
	p.ipSeen = p.seen
	// A device with several interfaces beacons from each of them: stay with one
	// address until it falls silent.
	if known && p.IP != old.IP && p.seen.Sub(old.ipSeen) < 2*Interval {
		p.IP, p.ipSeen = old.IP, old.ipSeen
	}
	r.peers[p.key()] = p
	old.seen, old.ipSeen = p.seen, p.ipSeen
	if !known || old != p {
		r.notify()
	}
}

func (r *Registry) Expire() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for key, p := range r.peers {
		if !p.Manual && r.now().Sub(p.seen) >= Expiry {
			delete(r.peers, key)
			r.notify()
		}
	}
}

func (r *Registry) List() []Peer {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]Peer, 0, len(r.peers))
	for _, p := range r.peers {
		out = append(out, p)
	}
	slices.SortFunc(out, func(a, b Peer) int {
		// The network entries first, then the Bluetooth ones.
		if a.Bluetooth() != b.Bluetooth() {
			if a.Bluetooth() {
				return 1
			}
			return -1
		}
		return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.ID, b.ID))
	})
	return out
}

// AddManual checks addr (host or host:port) through /api/info and keeps it.
func (r *Registry) AddManual(ctx context.Context, addr string, defaultPort int) (Peer, error) {
	host, portText, err := net.SplitHostPort(addr)
	if err != nil {
		host, portText = addr, strconv.Itoa(defaultPort)
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		return Peer{}, fmt.Errorf("bad port in %q", addr)
	}
	p := Peer{Beacon: Beacon{App: app, V: proto, Port: port}, IP: host, Manual: true}
	timeout := 5 * time.Second
	if bt.Is(host) {
		timeout = bt.DialTimeout + 5*time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.URL()+"/api/info", nil)
	if err != nil {
		return Peer{}, err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return Peer{}, err
	}
	defer res.Body.Close()
	var info struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Games  int    `json:"games"`
		OS     struct{ ID string }
		Device struct{ ID string }
	}
	if res.StatusCode != http.StatusOK {
		return Peer{}, fmt.Errorf("%s: %s", addr, res.Status)
	}
	if err := json.NewDecoder(res.Body).Decode(&info); err != nil || info.ID == "" {
		return Peer{}, fmt.Errorf("%s: not a pixelbeam server", addr)
	}
	if info.ID == r.self {
		return Peer{}, errors.New("that is this device")
	}
	p.ID, p.Name, p.Games, p.OS, p.Device = info.ID, info.Name, info.Games, info.OS.ID, info.Device.ID
	r.put(p)
	return p, nil
}
