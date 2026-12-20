package server

import (
	"net/http/httptest"
	"testing"

	"pixelbeam/internal/library"
)

func TestCancelUpload(t *testing.T) {
	s := &Server{byID: map[string]library.Game{"snes/a.sfc": {TotalSize: 100}}}
	r := httptest.NewRequest("GET", "/api/file", nil)
	w, ok := s.track(httptest.NewRecorder(), r, "snes/a.sfc", "a.sfc")
	if !ok {
		t.Fatal("refused")
	}
	u := s.uploads[0]
	s.Cancel(u.Peer, u.ID)
	if _, err := w.Write([]byte("x")); err == nil {
		t.Fatal("still sending")
	}
	if _, ok := s.track(httptest.NewRecorder(), r, "snes/a.sfc", "a.sfc"); ok {
		t.Fatal("the reconnect is served")
	}
	if _, ok := s.track(httptest.NewRecorder(), r, "snes/a.sfc", "a.sfc"); !ok || u.Canceled {
		t.Fatal("a later download is refused")
	}
}
