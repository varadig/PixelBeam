package core

import (
	"context"
	"testing"
	"time"

	"pixelbeam/internal/config"
	"pixelbeam/internal/detect"
	"pixelbeam/internal/platform"
)

func TestSavedPeer(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	open := func(dir string) *Core {
		cfg, _, err := config.Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		cfg.HTTPPort, cfg.DiscoveryPort = 0, 0
		p := &platform.Platform{Config: cfg, DataDir: dir, Facts: &detect.Facts{}}
		c, err := New(p, Options{})
		if err != nil {
			t.Fatal(err)
		}
		c.Start(ctx)
		return c
	}
	other := open(t.TempDir())
	dir := t.TempDir()
	first := open(dir)
	for range 2 {
		if _, err := first.AddPeer(ctx, other.Addr()); err != nil {
			t.Fatal(err)
		}
	}
	saved, _, err := config.Load(dir)
	if err != nil || len(saved.SavedPeers) != 1 || saved.SavedPeers[0].Addr != other.Addr() {
		t.Fatalf("saved %v, %v", saved.SavedPeers, err)
	}

	again := open(dir)
	deadline := time.Now().Add(5 * time.Second)
	for {
		for _, p := range again.PeerList() {
			if p.ID == other.id && p.Manual {
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("not reconnected: %v", again.PeerList())
		}
		time.Sleep(20 * time.Millisecond)
	}
}
