package main

import (
	"context"
	"crypto/subtle"
	_ "embed"
	"encoding/json"
	"errors"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"pixelbeam/internal/config"
	"pixelbeam/internal/core"
	"pixelbeam/internal/library"
	"pixelbeam/internal/systems"
)

//go:embed index.html
var page []byte

const retryMissing = 30 * time.Second

type settings struct {
	Shares   []library.Share `json:"shares"`
	Incoming string          `json:"incoming"` // empty: nothing is accepted
	Saves    string          `json:"saves"`    // empty: no saves are kept
}

type admin struct {
	core     *core.Core
	file     string
	password string
	rescan   chan struct{}

	mu       sync.Mutex
	set      settings
	reports  []library.ShareReport
	scanning bool
}

func newAdmin(c *core.Core, dir, password string) (*admin, error) {
	a := &admin{
		core: c, file: filepath.Join(dir, "server.json"), password: password,
		rescan: make(chan struct{}, 1), set: settings{Shares: []library.Share{}},
	}
	data, err := os.ReadFile(a.file)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return nil, err
	default:
		if err := json.Unmarshal(data, &a.set); err != nil {
			return nil, errors.New("server.json: " + err.Error())
		}
	}
	a.apply()
	return a, nil
}

func (a *admin) apply() {
	a.mu.Lock()
	set := a.set
	a.scanning = true
	a.mu.Unlock()
	a.core.SetShares(set.Shares, set.Incoming)
	a.core.SetSaveStore(set.Saves)
	select {
	case a.rescan <- struct{}{}:
	default:
	}
}

// run scans in the background, and again when a missing folder appears: at boot
// the disks may be mounted after we start.
func (a *admin) run(ctx context.Context) {
	tick := time.NewTicker(retryMissing)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-a.rescan:
		case <-tick.C:
			if !a.appeared() {
				continue
			}
		}
		a.scan()
	}
}

func (a *admin) scan() {
	a.mu.Lock()
	a.scanning = true
	a.mu.Unlock()
	a.core.Rescan()
	reports := a.core.Reports()
	a.mu.Lock()
	defer a.mu.Unlock()
	a.reports, a.scanning = reports, len(a.rescan) > 0
}

func (a *admin) appeared() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	for i, r := range a.reports {
		if r.Missing && i < len(a.set.Shares) {
			if _, err := os.Stat(a.set.Shares[i].Path); err == nil {
				return true
			}
		}
	}
	return false
}

func (a *admin) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(page)
	})
	mux.HandleFunc("GET /api/state", a.handleState)
	mux.HandleFunc("GET /api/dirs", a.handleDirs)
	mux.HandleFunc("POST /api/settings", a.handleSettings)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, password, _ := r.BasicAuth()
		if user != "admin" || subtle.ConstantTimeCompare([]byte(password), []byte(a.password)) != 1 {
			time.Sleep(300 * time.Millisecond)
			w.Header().Set("WWW-Authenticate", `Basic realm="PixelBeam server", charset="UTF-8"`)
			http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

type state struct {
	settings
	Name     string                `json:"name"`
	PinMode  bool                  `json:"pinMode"`
	PIN      string                `json:"pin"`
	Games    int                   `json:"games"`
	Scanning bool                  `json:"scanning"`
	Reports  []library.ShareReport `json:"reports"`
	Problems []string              `json:"problems"`
	Peers    []string              `json:"peers"`
	Systems  [][2]string           `json:"systems"`
}

func (a *admin) handleState(w http.ResponseWriter, _ *http.Request) {
	a.mu.Lock()
	s := state{settings: a.set, Scanning: a.scanning, Reports: a.reports}
	a.mu.Unlock()
	s.Name, s.PinMode, s.PIN = a.core.Name(), a.core.Config().RequirePin, a.core.PIN()
	s.Games, s.Problems = len(a.core.Local()), a.core.Problems()
	for _, p := range a.core.PeerList() {
		s.Peers = append(s.Peers, p.Name)
	}
	for _, id := range systems.IDs() {
		sys, _ := systems.Get(id)
		s.Systems = append(s.Systems, [2]string{id, sys.Name})
	}
	reply(w, s)
}

func (a *admin) handleDirs(w http.ResponseWriter, r *http.Request) {
	dir := filepath.Clean("/" + r.URL.Query().Get("path"))
	entries, err := os.ReadDir(dir)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	names := []string{}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if info, err := os.Stat(filepath.Join(dir, e.Name())); err == nil && info.IsDir() {
			names = append(names, e.Name())
		}
	}
	slices.SortFunc(names, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) })
	reply(w, map[string]any{"path": filepath.ToSlash(dir), "dirs": names})
}

type change struct {
	settings
	Name    string `json:"name"`
	PinMode bool   `json:"pinMode"`
}

func (c *change) check() error {
	folder := func(p string) (string, error) {
		clean := filepath.Clean(p)
		if !filepath.IsAbs(clean) || filepath.Dir(clean) == clean {
			return "", errors.New("not a folder that can be shared: " + p)
		}
		return clean, nil
	}
	if c.Shares == nil {
		c.Shares = []library.Share{}
	}
	for i := range c.Shares {
		s := &c.Shares[i]
		var err error
		if s.Path, err = folder(s.Path); err != nil {
			return err
		}
		if _, ok := systems.Get(s.System); s.System != "" && !ok {
			return errors.New("unknown system: " + s.System)
		}
	}
	if c.Incoming != "" {
		var err error
		if c.Incoming, err = folder(c.Incoming); err != nil {
			return err
		}
	}
	if c.Saves != "" {
		var err error
		if c.Saves, err = folder(c.Saves); err != nil {
			return err
		}
	}
	return nil
}

func (a *admin) handleSettings(w http.ResponseWriter, r *http.Request) {
	// A web page of another origin cannot send this type without being refused.
	if kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); kind != "application/json" {
		http.Error(w, "want application/json", http.StatusUnsupportedMediaType)
		return
	}
	var c change
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&c)
	if err == nil {
		err = c.check()
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	data, err := json.MarshalIndent(c.settings, "", "  ")
	if err == nil {
		err = os.WriteFile(a.file, append(data, '\n'), 0o644)
	}
	if err == nil {
		err = a.core.SetConfig(func(x *config.Config) {
			x.DeviceName, x.RequirePin = strings.TrimSpace(c.Name), c.PinMode
		})
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	a.mu.Lock()
	a.set, a.reports = c.settings, nil
	a.mu.Unlock()
	a.apply()
	w.WriteHeader(http.StatusNoContent)
}
