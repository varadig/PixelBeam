package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pixelbeam/internal/config"
	"pixelbeam/internal/core"
	"pixelbeam/internal/detect"
	"pixelbeam/internal/library"
	"pixelbeam/internal/platform"
	"pixelbeam/internal/profiles"
	"pixelbeam/internal/server"
	"pixelbeam/internal/transfer"
)

func newCore(t *testing.T) *core.Core {
	t.Helper()
	cfg := config.Default()
	cfg.HTTPPort = 0
	c, err := core.New(&platform.Platform{
		OS: profiles.Builtin().OS["generic-linux"], Facts: &detect.Facts{}, Config: cfg, DataDir: t.TempDir(),
	}, core.Options{Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c
}

func TestSettings(t *testing.T) {
	games := filepath.Join(t.TempDir(), "snes")
	os.MkdirAll(games, 0o755)
	os.WriteFile(filepath.Join(games, "One.sfc"), []byte("data"), 0o644)
	dir := t.TempDir()
	c := newCore(t)
	a, err := newAdmin(c, dir, "secret")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c.Start(ctx)
	web := httptest.NewServer(a.handler())
	defer web.Close()

	do := func(method, path, password, kind, body string) *http.Response {
		req, _ := http.NewRequest(method, web.URL+path, strings.NewReader(body))
		if password != "" {
			req.SetBasicAuth("admin", password)
		}
		if kind != "" {
			req.Header.Set("Content-Type", kind)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { res.Body.Close() })
		return res
	}
	body, _ := json.Marshal(change{settings: settings{Shares: []library.Share{{Path: games}}}, Name: "nas"})

	for _, x := range []struct {
		password, kind, body string
		want                 int
	}{
		{"", "application/json", string(body), http.StatusUnauthorized},
		{"wrong", "application/json", string(body), http.StatusUnauthorized},
		{"secret", "text/plain", string(body), http.StatusUnsupportedMediaType},
		{"secret", "application/json", `{"shares":[{"path":"relative"}]}`, http.StatusBadRequest},
		{"secret", "application/json", string(body), http.StatusNoContent},
	} {
		if got := do("POST", "/api/settings", x.password, x.kind, x.body).StatusCode; got != x.want {
			t.Errorf("%q %s %s: %d, want %d", x.password, x.kind, x.body, got, x.want)
		}
	}
	a.scan()

	var s state
	json.NewDecoder(do("GET", "/api/state", "secret", "", "").Body).Decode(&s)
	if s.Games != 1 || s.Name != "nas" || len(s.Reports) != 1 || s.Reports[0].Games != 1 {
		t.Errorf("state = %+v", s)
	}
	if again, err := newAdmin(c, dir, "secret"); err != nil || len(again.set.Shares) != 1 {
		t.Errorf("settings not saved: %v", err)
	}
	remote, err := core.RemoteGames(ctx, transfer.Source{URL: "http://" + c.Addr()})
	if err != nil || len(remote) != 1 {
		t.Fatalf("remote games = %v, %v", remote, err)
	}
	res, err := http.Get("http://" + c.Addr() + "/api/file?game=" + url.QueryEscape(remote[0].ID) + "&file=One.sfc")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Errorf("download: %s", res.Status)
	}
}

func TestIncoming(t *testing.T) {
	sender, receiver := newCore(t), newCore(t)
	from, to := t.TempDir(), t.TempDir()
	os.MkdirAll(filepath.Join(from, "snes"), 0o755)
	os.WriteFile(filepath.Join(from, "snes", "One.sfc"), []byte("data"), 0o644)
	sender.SetShares([]library.Share{{Path: from}}, "")
	sender.Rescan()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sender.Start(ctx)
	receiver.Start(ctx)

	peer, err := sender.AddPeer(ctx, receiver.Addr())
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{sender.Local()[0].ID}
	if _, err := sender.Send(ctx, peer, "", ids); err != server.ErrDeclined {
		t.Errorf("without an incoming folder: %v", err)
	}
	receiver.SetShares(nil, to)
	if n, err := sender.Send(ctx, peer, "", ids); err != nil || n != 1 {
		t.Errorf("with an incoming folder: %d, %v", n, err)
	}
}
