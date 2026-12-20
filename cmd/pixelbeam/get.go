package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"time"

	"pixelbeam/internal/core"
	"pixelbeam/internal/disk"
	"pixelbeam/internal/library"
	"pixelbeam/internal/platform"
	"pixelbeam/internal/transfer"
)

// get downloads one game, or lists the peer's games if no id is given.
func get(w io.Writer, p *platform.Platform, f flags) error {
	addr := f.get
	if _, _, err := net.SplitHostPort(addr); err != nil {
		addr = net.JoinHostPort(addr, strconv.Itoa(p.Config.HTTPPort))
	}
	src := transfer.Source{URL: "http://" + addr, PIN: f.pin}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	games, err := core.RemoteGames(ctx, src)
	if err != nil {
		return err
	}
	if f.gameID == "" {
		for _, g := range games {
			fmt.Fprintf(w, "%-60s %10s\n", g.ID, human(g.TotalSize))
		}
		return nil
	}
	i := slices.IndexFunc(games, func(g library.Game) bool { return g.ID == f.gameID })
	if i < 0 {
		return fmt.Errorf("the other device has no such game: %q", f.gameID)
	}

	local, _ := library.Scan(p.RomRoots, library.Options{Folders: p.OS.SystemFolders, Extensions: p.Extensions})
	layout := transfer.Layout{
		Roots: p.RomRoots, Folders: p.OS.SystemFolders, Overrides: p.Config.SystemOverrides,
		Local: local, MuOS: p.OS.ID == "muos",
	}
	q := transfer.New(transfer.Options{Target: layout.Target, Free: disk.Free, Verify: func() bool { return p.Config.Verify }})
	q.Add(src, games[i])
	go q.Run(ctx)

	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return errors.New("interrupted; run again to resume")
		case <-q.Changed:
		case <-tick.C:
		}
		it := q.Items()[0]
		percent := int64(100)
		if it.Total > 0 {
			percent = it.Done * 100 / it.Total
		}
		if it.State == transfer.Running {
			fmt.Fprintf(w, "\r%3d%%  %s / %s  %s/s  left: %s   ", percent,
				human(it.Done), human(it.Total), human(int64(it.Speed)), it.ETA.Round(time.Second))
			continue
		}
		if it.State == transfer.Waiting {
			continue
		}
		fmt.Fprintf(w, "\r%s: %s -> %s\n", it.State, it.Game.Title, it.Dir)
		if it.Warning != "" {
			fmt.Fprintln(w, "!", it.Warning)
		}
		if it.Err != "" {
			return errors.New(it.Err)
		}
		return nil
	}
}
