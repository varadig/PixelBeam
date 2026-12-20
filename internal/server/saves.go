package server

import (
	"context"
	"encoding/json"
	"errors"
	"mime"
	"net"
	"net/http"

	"pixelbeam/internal/saves"
)

const maxSaveOffer = 1 << 20

// SaveOffer asks the receiver to take saves from the sender.
type SaveOffer struct {
	ID   string      `json:"id"`
	Name string      `json:"name"`
	Port int         `json:"port"`
	PIN  string      `json:"pin,omitempty"`
	Sets []saves.Set `json:"sets"`
}

type SaveResult struct {
	Written int      `json:"written"`
	Same    int      `json:"same"`
	Failed  []string `json:"failed,omitempty"`
}

// box returns nil where saves are not kept, such as a server without a folder.
func (s *Server) box(w http.ResponseWriter) *saves.Box {
	var b *saves.Box
	if s.Saves != nil {
		b = s.Saves()
	}
	if b == nil {
		http.Error(w, "saves are not kept here", http.StatusForbidden)
	}
	return b
}

func (s *Server) handleSaves(w http.ResponseWriter, _ *http.Request) {
	if b := s.box(w); b != nil {
		reply(w, b.List())
	}
}

func (s *Server) handleSaveFile(w http.ResponseWriter, r *http.Request) {
	b := s.box(w)
	if b == nil {
		return
	}
	q := r.URL.Query()
	set := saves.Set{Device: q.Get("device"), System: q.Get("system"), Name: q.Get("name"), Version: q.Get("version")}
	content, ok := b.Open(set, q.Get("core"), q.Get("suffix"))
	if !ok {
		http.Error(w, http.StatusText(http.StatusNotFound), http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	if s.OnSaveSent != nil {
		w = counter{w, func(n int) bool { s.OnSaveSent(n); return true }}
	}
	defer content.Close()
	http.ServeContent(w, r, "", content.MTime, content)
}

// SaveHandler takes the offered saves and answers when they are written.
type SaveHandler func(ctx context.Context, ip string, o SaveOffer) (SaveResult, error)

func (s *Server) handleSaveOffer(w http.ResponseWriter, r *http.Request) {
	kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if kind != "application/json" {
		http.Error(w, "want application/json", http.StatusUnsupportedMediaType)
		return
	}
	var o SaveOffer
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxSaveOffer)).Decode(&o)
	if err != nil || o.Port < 1 || o.Port > 65535 || len(o.Sets) == 0 {
		http.Error(w, "bad offer", http.StatusBadRequest)
		return
	}
	if s.OnSaves == nil {
		http.Error(w, "declined", http.StatusForbidden)
		return
	}
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	res, err := s.OnSaves(r.Context(), ip, o)
	switch {
	case errors.Is(err, ErrDeclined):
		http.Error(w, "declined", http.StatusForbidden)
	case err != nil:
		http.Error(w, err.Error(), http.StatusBadGateway)
	default:
		reply(w, res)
	}
}
