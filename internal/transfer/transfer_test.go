package transfer

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"pixelbeam/internal/library"
	"pixelbeam/internal/server"
)

var bin = bytes.Repeat([]byte("0123456789abcdef"), 100_000)

type peer struct {
	src   Source
	games []library.Game
	mu    sync.Mutex
	cuts  int // that many file requests are aborted half way
	seen  []string
}

type half struct {
	http.ResponseWriter
	left int
}

func (h *half) Write(p []byte) (int, error) {
	if len(p) > h.left {
		h.ResponseWriter.Write(p[:h.left])
		h.ResponseWriter.(http.Flusher).Flush()
		panic(http.ErrAbortHandler)
	}
	h.left -= len(p)
	return h.ResponseWriter.Write(p)
}

func newPeer(t *testing.T, files map[string][]byte, pin string) *peer {
	t.Helper()
	root := t.TempDir()
	for name, data := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	games, _ := library.Scan([]string{root}, library.Options{})
	s := server.New(server.Info{ID: "x"}, []string{root}, pin, nil)
	s.SetGames(games)
	p := &peer{games: games}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/file" {
			p.mu.Lock()
			p.seen = append(p.seen, r.Header.Get("Range"))
			cut := p.cuts > 0
			p.cuts--
			p.mu.Unlock()
			if cut {
				w = &half{w, 300_000}
			}
		}
		s.Handler().ServeHTTP(w, r)
	}))
	t.Cleanup(ts.Close)
	p.src = Source{URL: ts.URL, PIN: pin}
	return p
}

func run(t *testing.T, o Options, src Source, games ...library.Game) []Item {
	t.Helper()
	if o.Backoff == nil {
		o.Backoff = []time.Duration{time.Millisecond, time.Millisecond, time.Millisecond}
	}
	q := New(o)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	for _, g := range games {
		q.Add(src, g)
	}
	go q.Run(ctx)
	for {
		items := q.Items()
		busy := false
		for _, it := range items {
			busy = busy || it.State <= Running
		}
		if !busy {
			return items
		}
		select {
		case <-ctx.Done():
			t.Fatal("timeout")
		case <-q.Changed:
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func options(roots ...string) Options {
	return Options{Target: Layout{Roots: roots}.Target, Verify: func() bool { return true }}
}

func same(t *testing.T, path string, want []byte) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, want) {
		t.Errorf("%s: %d bytes, %v", path, len(got), err)
	}
}

func clean(t *testing.T, dir string) {
	t.Helper()
	if left, _ := filepath.Glob(filepath.Join(dir, "*.part")); len(left) > 0 {
		t.Error("leftovers", left)
	}
}

var cue = []byte("FILE \"Disc.bin\" BINARY\n")

func TestTwoPeersWithInterruption(t *testing.T) {
	a := newPeer(t, map[string][]byte{"psx/Disc.cue": cue, "psx/Disc.bin": bin}, "1234")
	b := newPeer(t, map[string][]byte{"snes/Árvíz.sfc": []byte("rom")}, "")
	a.cuts = 2
	root := t.TempDir()

	for _, p := range []*peer{a, b} {
		for _, it := range run(t, options(root), p.src, p.games...) {
			if it.State != Done || it.Done != it.Total {
				t.Fatalf("%+v", it)
			}
		}
	}
	same(t, filepath.Join(root, "psx", "Disc.bin"), bin)
	same(t, filepath.Join(root, "psx", "Disc.cue"), cue)
	same(t, filepath.Join(root, "snes", "Árvíz.sfc"), []byte("rom"))
	clean(t, filepath.Join(root, "psx"))
	if len(a.seen) != 4 || a.seen[0] != "" || a.seen[1] != "bytes=300000-" || a.seen[2] != "bytes=600000-" {
		t.Error("ranges:", a.seen)
	}
}

func TestResumeAfterRestart(t *testing.T) {
	p := newPeer(t, map[string][]byte{"psx/Disc.bin": bin}, "")
	p.cuts = 1
	root := t.TempDir()
	o := options(root)
	o.Backoff = []time.Duration{}
	if it := run(t, o, p.src, p.games...)[0]; it.State != Failed {
		t.Fatalf("%+v", it)
	}
	if _, err := os.Stat(filepath.Join(root, "psx", "Disc.bin")); err == nil {
		t.Fatal("half file visible")
	}
	if it := run(t, options(root), p.src, p.games...)[0]; it.State != Done {
		t.Fatalf("%+v", it)
	}
	if p.seen[1] != "bytes=300000-" {
		t.Error(p.seen)
	}
	same(t, filepath.Join(root, "psx", "Disc.bin"), bin)

	// A part of another source version must not be resumed.
	dest := filepath.Join(root, "psx", "Disc.bin")
	os.Remove(dest)
	os.WriteFile(dest+".part", []byte("garbage"), 0o644)
	os.WriteFile(dest+".etag.part", []byte(`"1-1"`), 0o644)
	if it := run(t, options(root), p.src, p.games...)[0]; it.State != Done {
		t.Fatalf("%+v", it)
	}
	same(t, dest, bin)
}

func TestConflicts(t *testing.T) {
	p := newPeer(t, map[string][]byte{"snes/a.sfc": []byte("new content")}, "")
	root := t.TempDir()
	dest := filepath.Join(root, "snes", "a.sfc")
	os.MkdirAll(filepath.Dir(dest), 0o755)
	os.WriteFile(dest, []byte("old"), 0o644)

	if it := run(t, options(root), p.src, p.games...)[0]; it.State != Skipped || it.Err == "" {
		t.Fatalf("%+v", it)
	}
	same(t, dest, []byte("old"))

	o := options(root)
	o.Decide = func(Conflict) Decision { return Rename }
	run(t, o, p.src, p.games...)
	same(t, dest, []byte("old"))
	same(t, filepath.Join(root, "snes", "a (2).sfc"), []byte("new content"))

	o.Decide = func(Conflict) Decision { return Overwrite }
	run(t, o, p.src, p.games...)
	same(t, dest, []byte("new content"))

	if it := run(t, options(root), p.src, p.games...)[0]; it.State != Skipped || it.Err != "" {
		t.Fatalf("same size: %+v", it)
	}
}

func TestFailures(t *testing.T) {
	p := newPeer(t, map[string][]byte{"snes/a.sfc": []byte("rom")}, "1234")
	root := t.TempDir()

	o := options(root)
	o.Free = func(string) (uint64, error) { return 1 << 20, nil }
	if it := run(t, o, p.src, p.games...)[0]; it.State != Failed {
		t.Fatal("no space check", it.State)
	}
	if it := run(t, options(root), Source{URL: p.src.URL, PIN: "0000"}, p.games...)[0]; it.State != Failed || len(p.seen) != 1 {
		t.Fatal("bad pin retried", it.State, p.seen)
	}
}

func TestHostilePeer(t *testing.T) {
	root := t.TempDir()
	for _, g := range []library.Game{
		{ID: "1", System: "snes", Files: []library.File{{Path: "../evil.sfc", Size: 1}}},
		{ID: "2", System: "snes", Files: []library.File{{Path: "/etc/evil", Size: 1}}},
		{ID: "3", System: "snes", Files: []library.File{{Path: ".bashrc", Size: 1}}},
		{ID: "4", System: "unknown:ports", Files: []library.File{{Path: "x.sh", Size: 1}}},
		{ID: "5", System: "unknown:ports.", Files: []library.File{{Path: "x.sh", Size: 1}}},
		{ID: "6", System: "unknown:..", Files: []library.File{{Path: "x.sh", Size: 1}}},
		{ID: "7", System: "unknown:a/b", Files: []library.File{{Path: "x.sh", Size: 1}}},
		{ID: "8", System: "snes"},
	} {
		if it := run(t, options(root), Source{URL: "http://127.0.0.1:1"}, g)[0]; it.State != Failed {
			t.Errorf("%s accepted: %+v", g.ID, it)
		}
	}
	if entries, _ := os.ReadDir(root); len(entries) != 0 {
		t.Error("created", entries)
	}
}

func TestTarget(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	for _, d := range []string{a + "/Sega Genesis", b + "/Sega - Genesis", b + "/megadrive"} {
		os.MkdirAll(d, 0o755)
	}
	local := []library.Game{}
	for i := range 3 {
		local = append(local, library.Game{ID: strconv.Itoa(i), Dir: filepath.Join(b, "Sega - Genesis")})
	}
	l := Layout{Roots: []string{a, b}, Local: local, MuOS: true, Folders: map[string][]string{"psx": {"PS"}}}
	check := func(system, want string, warned bool) {
		t.Helper()
		dir, warning, err := l.Target(system)
		if err != nil || dir != filepath.FromSlash(want) && dir != filepath.Clean(want) || (warning != "") != warned {
			t.Errorf("%s: %q %q %v, want %q", system, dir, warning, err, want)
		}
	}
	check("md", b+"/Sega - Genesis", false)
	check("psx", filepath.Join(b, "PS"), true)
	l.Overrides = map[string]string{"md": "Sega Genesis"}
	check("md", filepath.Join(a, "Sega Genesis"), false)
}
