// Package server is the HTTP API other devices download from. Nothing can be
// written through it: to send a game or a save is to ask the other side to
// download it.
package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"pixelbeam/internal/library"
	"pixelbeam/internal/saves"
	"pixelbeam/internal/systems"
)

const (
	PinHeader   = "X-PixelBeam-Pin"
	maxBadPins  = 5
	pinLockTime = time.Minute
)

type OSInfo struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version string `json:"version"`
}

type Display struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

type DeviceInfo struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Arch    string  `json:"arch"`
	Display Display `json:"display"`
}

type Info struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Version   string     `json:"version"`
	Games     int        `json:"games"`
	FreeBytes uint64     `json:"freeBytes"`
	OS        OSInfo     `json:"os"`
	Device    DeviceInfo `json:"device"`
}

type SystemInfo struct {
	System    string `json:"system"`
	Name      string `json:"name"`
	Count     int    `json:"count"`
	TotalSize int64  `json:"totalSize"`
}

type Server struct {
	OnOffer OfferHandler // set before serving
	OnSaves SaveHandler
	Pushes  Pushing
	Play    Playing // nil: not here
	// OnSaveSent counts the bytes of saves taken from us.
	OnSaveSent func(n int)
	Saves      func() *saves.Box

	info  Info
	roots []string
	pin   string
	free  func() uint64

	mu      sync.RWMutex
	games   []library.Game
	byID    map[string]library.Game
	hashes  map[string]string
	bad     map[string]badPin
	uploads []*Upload
}

type badPin struct {
	count int
	since time.Time
}

// New serves games found under roots. An empty pin turns the PIN check off.
func New(info Info, roots []string, pin string, free func() uint64) *Server {
	return &Server{
		info: info, roots: roots, pin: pin, free: free,
		byID: map[string]library.Game{}, hashes: map[string]string{}, bad: map[string]badPin{},
	}
}

func (s *Server) SetGames(games []library.Game) {
	byID := make(map[string]library.Game, len(games))
	for _, g := range games {
		byID[g.ID] = g
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.games, s.byID = games, byID
}

// SetPIN turns the PIN check on, or off with an empty pin.
func (s *Server) SetPIN(pin string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pin, s.bad = pin, map[string]badPin{}
}

func (s *Server) SetRoots(roots []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.roots = roots
}

func (s *Server) SetName(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.info.Name = name
}

func (s *Server) list() []library.Game {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.games
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	// Open even in PIN mode: adding a peer by IP address needs it.
	mux.HandleFunc("GET /api/info", s.handleInfo)
	mux.HandleFunc("GET /api/systems", s.guard(s.handleSystems))
	mux.HandleFunc("GET /api/library", s.guard(s.handleLibrary))
	mux.HandleFunc("GET /api/file", s.guard(s.handleFile))
	mux.HandleFunc("GET /api/hash", s.guard(s.handleHash))
	mux.HandleFunc("POST /api/offer", s.guard(s.handleOffer))
	mux.HandleFunc("GET /api/play", s.guard(s.handlePlayInfo))
	mux.HandleFunc("POST /api/play", s.guard(s.handleInvite))
	mux.HandleFunc("POST /api/play/answer", s.guard(s.handleAnswer))
	mux.HandleFunc("GET /api/saves", s.guard(s.handleSaves))
	mux.HandleFunc("GET /api/savefile", s.guard(s.handleSaveFile))
	mux.HandleFunc("POST /api/saveoffer", s.guard(s.handleSaveOffer))
	mux.HandleFunc("POST /api/savepush", s.guard(s.handleSavePush))
	mux.HandleFunc("POST /api/savepush/set", s.guard(s.handleSaveSet))
	return mux
}

func (s *Server) guard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if status := s.checkPin(r); status != http.StatusOK {
			http.Error(w, http.StatusText(status), status)
			return
		}
		next(w, r)
	}
}

// checkPin locks an address out for a while: four digits are quick to guess.
func (s *Server) checkPin(r *http.Request) int {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pin == "" {
		return http.StatusOK
	}
	b := s.bad[host]
	if time.Since(b.since) > pinLockTime {
		b = badPin{since: time.Now()}
	}
	if b.count >= maxBadPins {
		return http.StatusTooManyRequests
	}
	got := r.Header.Get(PinHeader)
	if got == s.pin {
		delete(s.bad, host)
		return http.StatusOK
	}
	if got != "" {
		b.count++
		s.bad[host] = b
	}
	return http.StatusUnauthorized
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func (s *Server) handleInfo(w http.ResponseWriter, _ *http.Request) {
	s.mu.RLock()
	info := s.info
	s.mu.RUnlock()
	info.Games = len(s.list())
	if s.free != nil {
		info.FreeBytes = s.free()
	}
	reply(w, info)
}

func (s *Server) handleSystems(w http.ResponseWriter, _ *http.Request) {
	index := map[string]int{}
	out := []SystemInfo{}
	for _, g := range s.list() {
		i, ok := index[g.System]
		if !ok {
			i = len(out)
			index[g.System] = i
			sys, _ := systems.Get(g.System)
			out = append(out, SystemInfo{System: g.System, Name: sys.Name})
		}
		out[i].Count++
		out[i].TotalSize += g.TotalSize
	}
	reply(w, out)
}

func (s *Server) handleLibrary(w http.ResponseWriter, r *http.Request) {
	system := r.URL.Query().Get("system")
	out := []library.Game{}
	for _, g := range s.list() {
		if system == "" || g.System == system {
			out = append(out, g)
		}
	}
	reply(w, out)
}

// open returns an indexed file; on failure it has already answered.
func (s *Server) open(w http.ResponseWriter, r *http.Request) (*os.File, os.FileInfo, bool) {
	q := r.URL.Query()
	name := q.Get("file")
	deny := func(status int) (*os.File, os.FileInfo, bool) {
		http.Error(w, http.StatusText(status), status)
		return nil, nil, false
	}
	if name != "" && (!filepath.IsLocal(filepath.FromSlash(name)) || strings.Contains(name, `\`)) {
		return deny(http.StatusForbidden)
	}
	s.mu.RLock()
	g, ok := s.byID[q.Get("game")]
	s.mu.RUnlock()
	if !ok || !slices.ContainsFunc(g.Files, func(f library.File) bool { return f.Path == name }) {
		return deny(http.StatusNotFound)
	}
	real, err := filepath.EvalSymlinks(filepath.Join(g.Dir, filepath.FromSlash(name)))
	if err != nil {
		return deny(http.StatusNotFound)
	}
	if !s.inside(real, g.Dir) {
		return deny(http.StatusForbidden)
	}
	file, err := os.Open(real)
	if err != nil {
		return deny(http.StatusNotFound)
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		file.Close()
		return deny(http.StatusNotFound)
	}
	return file, info, true
}

// inside reports whether the resolved path stays under a ROM root or under the
// game's system folder, which may itself be a symlink to another disk.
func (s *Server) inside(real, dir string) bool {
	s.mu.RLock()
	bases := append([]string{dir}, s.roots...)
	s.mu.RUnlock()
	for _, base := range bases {
		base, err := filepath.EvalSymlinks(base)
		if err != nil {
			continue
		}
		if rel, err := filepath.Rel(base, real); err == nil && filepath.IsLocal(rel) {
			return true
		}
	}
	return false
}

func (s *Server) handleFile(w http.ResponseWriter, r *http.Request) {
	file, info, ok := s.open(w, r)
	if !ok {
		return
	}
	defer file.Close()
	w.Header().Set("ETag", fmt.Sprintf(`"%d-%d"`, info.Size(), info.ModTime().Unix()))
	w.Header().Set("Content-Type", "application/octet-stream")
	if r.Method == http.MethodGet {
		q := r.URL.Query()
		tracked, ok := s.track(w, r, q.Get("game"), q.Get("file"))
		if !ok {
			http.Error(w, "canceled by the other device", http.StatusGone)
			return
		}
		w = tracked
	}
	http.ServeContent(w, r, "", info.ModTime(), file)
}

func (s *Server) handleHash(w http.ResponseWriter, r *http.Request) {
	file, info, ok := s.open(w, r)
	if !ok {
		return
	}
	defer file.Close()
	key := fmt.Sprintf("%s|%d|%d", file.Name(), info.Size(), info.ModTime().UnixNano())
	s.mu.RLock()
	sum := s.hashes[key]
	s.mu.RUnlock()
	if sum == "" {
		h := sha256.New()
		if _, err := io.Copy(h, file); err != nil {
			http.Error(w, "read error", http.StatusInternalServerError)
			return
		}
		sum = hex.EncodeToString(h.Sum(nil))
		s.mu.Lock()
		s.hashes[key] = sum
		s.mu.Unlock()
	}
	reply(w, map[string]string{"sha256": sum})
}
