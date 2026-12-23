package server

import (
	"context"
	"encoding/json"
	"errors"
	"mime"
	"net"
	"net/http"
)

// PlayInfo tells what this device can play together with.
type PlayInfo struct {
	Cores []string `json:"cores"`
	Bits  int      `json:"bits,omitempty"` // 32 or 64: some cores do not play across
}

// Invite asks to join a game the sender is about to host. The receiver answers
// later, by calling the sender back with the token: it may first have to bring
// up its screen, and so be another program than the one that took the request.
// The sender's address is taken from the connection.
type Invite struct {
	Name   string `json:"name"`
	Game   string `json:"game"` // the key both devices know it by
	SHA256 string `json:"sha256"`
	Core   string `json:"core"`
	Port   int    `json:"port"`
	PIN    string `json:"pin,omitempty"` // the sender's, for the answer
	Token  string `json:"token"`
}

// Answer is the reply to an invitation.
type Answer struct {
	Token string `json:"token"`
	Yes   bool   `json:"yes"`
}

var (
	ErrNoGame    = errors.New("the other device does not have this game")
	ErrOtherGame = errors.New("the other device has a different version of this game")
	ErrBusy      = errors.New("the other device is busy")
	ErrNoInvite  = errors.New("nobody is waiting for this answer")
)

// Playing is set on devices that can play together.
type Playing interface {
	PlayInfo() PlayInfo
	// Invited returns once the user is being asked, or has been refused.
	Invited(ctx context.Context, ip string, v Invite) error
	Answered(a Answer) error
}

func (s *Server) handlePlayInfo(w http.ResponseWriter, r *http.Request) {
	if s.Play == nil {
		http.NotFound(w, r)
		return
	}
	reply(w, s.Play.PlayInfo())
}

// decode reads a small JSON body; on failure it has already answered.
func (s *Server) decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if s.Play == nil {
		http.NotFound(w, r)
		return false
	}
	// A web page cannot send this type across origins without being refused.
	if kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); kind != "application/json" {
		http.Error(w, "want application/json", http.StatusUnsupportedMediaType)
		return false
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxOffer)).Decode(v); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return false
	}
	return true
}

func playError(w http.ResponseWriter, err error) {
	switch {
	case err == nil:
		reply(w, struct{}{})
	case errors.Is(err, ErrDeclined):
		http.Error(w, "declined", http.StatusForbidden)
	case errors.Is(err, ErrNoGame):
		http.Error(w, err.Error(), http.StatusGone)
	case errors.Is(err, ErrOtherGame):
		http.Error(w, err.Error(), http.StatusConflict)
	case errors.Is(err, ErrBusy):
		http.Error(w, err.Error(), http.StatusLocked)
	case errors.Is(err, ErrNoInvite):
		http.Error(w, err.Error(), http.StatusBadRequest)
	default:
		http.Error(w, err.Error(), http.StatusBadGateway)
	}
}

func (s *Server) handleInvite(w http.ResponseWriter, r *http.Request) {
	var v Invite
	if !s.decode(w, r, &v) {
		return
	}
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	playError(w, s.Play.Invited(r.Context(), ip, v))
}

func (s *Server) handleAnswer(w http.ResponseWriter, r *http.Request) {
	var a Answer
	if !s.decode(w, r, &a) {
		return
	}
	playError(w, s.Play.Answered(a))
}
