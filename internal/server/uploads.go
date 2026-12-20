package server

import (
	"context"
	"encoding/json"
	"errors"
	"mime"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Offer asks the receiver to download games from the sender. The sender's
// address is taken from the connection, never from the message.
type Offer struct {
	Name  string   `json:"name"`
	Port  int      `json:"port"`
	PIN   string   `json:"pin,omitempty"`
	Games []string `json:"games"`
	Saves bool     `json:"saves,omitempty"` // their saves too
}

type OfferReply struct {
	Accepted []string `json:"accepted"`
}

var ErrDeclined = errors.New("declined")

// OfferHandler returns the ids it has queued.
type OfferHandler func(ctx context.Context, ip string, o Offer) ([]string, error)

const (
	maxOffer   = 64 << 10
	stallAfter = 15 * time.Second
	forget     = 5 * time.Minute
)

type UploadState int

const (
	UploadWaiting UploadState = iota
	UploadRunning
	UploadDone
	UploadStopped
)

// Upload is a game another device is taking from us.
type Upload struct {
	Peer  string
	ID    string
	Title string
	Sent  int64
	Total int64
	State UploadState
	// Canceled: we stopped it; State is then UploadStopped.
	Canceled bool
	refuse   bool // the next request for it
	files    map[string]int64
	last     time.Time
}

func (s *Server) handleOffer(w http.ResponseWriter, r *http.Request) {
	// A web page cannot send this type across origins without being refused.
	kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if kind != "application/json" {
		http.Error(w, "want application/json", http.StatusUnsupportedMediaType)
		return
	}
	var o Offer
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxOffer)).Decode(&o)
	if err != nil || o.Port < 1 || o.Port > 65535 || len(o.Games) == 0 {
		http.Error(w, "bad offer", http.StatusBadRequest)
		return
	}
	if s.OnOffer == nil {
		http.Error(w, "declined", http.StatusForbidden)
		return
	}
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	ids, err := s.OnOffer(r.Context(), ip, o)
	switch {
	case errors.Is(err, ErrDeclined):
		http.Error(w, "declined", http.StatusForbidden)
	case err != nil:
		http.Error(w, err.Error(), http.StatusBadGateway)
	default:
		reply(w, OfferReply{ids})
	}
}

// upload finds or creates the entry; the caller holds s.mu.
func (s *Server) upload(peer, id string) *Upload {
	var waiting *Upload
	for _, u := range s.uploads {
		if u.ID != id {
			continue
		}
		if u.Peer == peer {
			return u
		}
		// The receiver may reach us from another of its addresses.
		if u.State == UploadWaiting {
			waiting = u
		}
	}
	if waiting != nil {
		waiting.Peer = peer
		return waiting
	}
	g := s.byID[id]
	u := &Upload{Peer: peer, ID: id, Title: g.Title, Total: g.TotalSize, files: map[string]int64{}}
	s.uploads = append(s.uploads, u)
	return u
}

// Expect lists the games a peer has agreed to take, before it asks for them.
func (s *Server) Expect(peer string, ids []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, id := range ids {
		if _, ok := s.byID[id]; !ok {
			continue
		}
		u := s.upload(peer, id)
		// A small game may be through before the reply reaches us.
		if u.State != UploadRunning && u.State != UploadDone {
			u.State, u.last = UploadWaiting, time.Now()
			u.Canceled, u.refuse = false, false
		}
	}
}

// Uploads lists what is being taken from us, oldest first.
func (s *Server) Uploads() []Upload {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	active := false
	for _, u := range s.uploads {
		if u.State == UploadRunning && now.Sub(u.last) > stallAfter {
			u.State = UploadStopped
		}
		active = active || now.Sub(u.last) < forget
	}
	// A queued game waits as long as anything else is still moving.
	s.uploads = slices.DeleteFunc(s.uploads, func(u *Upload) bool { return !active && u.State == UploadWaiting })
	out := make([]Upload, len(s.uploads))
	for i, u := range s.uploads {
		out[i] = *u
		out[i].files = nil
	}
	return out
}

// Cancel stops sending a game. The receiver's next request is refused, which it
// does not retry; a later one is served again.
func (s *Server) Cancel(peer, id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, u := range s.uploads {
		if u.Peer == peer && u.ID == id && u.State != UploadDone {
			u.State, u.Canceled, u.refuse, u.last = UploadStopped, true, true, time.Now()
		}
	}
}

type counter struct {
	http.ResponseWriter
	add func(int) bool
}

func (c counter) Write(p []byte) (int, error) {
	n, err := c.ResponseWriter.Write(p)
	if !c.add(n) && err == nil {
		err = errors.New("canceled")
	}
	return n, err
}

// track counts the bytes of one file request; false: the upload was cancelled.
func (s *Server) track(w http.ResponseWriter, r *http.Request, id, file string) (http.ResponseWriter, bool) {
	peer, _, _ := net.SplitHostPort(r.RemoteAddr)
	var from int64
	if v, ok := strings.CutPrefix(r.Header.Get("Range"), "bytes="); ok {
		from, _ = strconv.ParseInt(strings.TrimSuffix(v, "-"), 10, 64)
	}
	s.mu.Lock()
	u := s.upload(peer, id)
	if u.refuse {
		u.refuse = false
		s.mu.Unlock()
		return nil, false
	}
	u.Canceled = false
	if u.State == UploadDone {
		u.files = map[string]int64{}
	}
	u.State, u.last = UploadRunning, time.Now()
	u.files[file] = from
	u.count()
	s.mu.Unlock()
	return counter{w, func(n int) bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		if u.Canceled {
			return false
		}
		u.files[file] += int64(n)
		u.last = time.Now()
		u.count()
		return true
	}}, true
}

func (u *Upload) count() {
	u.Sent = 0
	for _, n := range u.files {
		u.Sent += n
	}
	if u.Sent >= u.Total {
		u.Sent, u.State = u.Total, UploadDone
	}
}
