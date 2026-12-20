package transfer

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"pixelbeam/internal/library"
)

func TestCancelRunning(t *testing.T) {
	hs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The second file arrives only halfway.
		if r.URL.Query().Get("file") == "g/a.cue" {
			w.Header().Set("Content-Length", "8")
			w.Write([]byte("half"))
			w.(http.Flusher).Flush()
			<-r.Context().Done()
			return
		}
		w.Write([]byte("data"))
	}))
	defer hs.Close()
	dir := t.TempDir()
	q := New(Options{Target: func(string) (string, string, error) { return dir, "", nil }})
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	go q.Run(ctx)
	id := q.Add(Source{URL: hs.URL}, library.Game{ID: "g/a.cue", System: "psx", Files: []library.File{{Path: "g/a.cue", Size: 8}, {Path: "g/a.bin", Size: 4}}})

	wait := func(ok func(Item) bool) {
		t.Helper()
		for end := time.Now().Add(5 * time.Second); !ok(q.Items()[0]); time.Sleep(10 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatal("timeout", q.Items())
			}
		}
	}
	wait(func(Item) bool { _, err := os.Stat(dir + "/g/a.cue.part"); return err == nil })
	q.Cancel(id)
	wait(func(it Item) bool { return it.State == Canceled })
	if left, _ := os.ReadDir(dir + "/g"); len(left) != 0 {
		t.Fatal("left behind", left)
	}
	if it := q.Items()[0]; it.Err != "" {
		t.Fatal(it.Err)
	}
}
