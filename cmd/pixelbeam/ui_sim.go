//go:build sim

package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	"pixelbeam/internal/core"
	"pixelbeam/internal/platform"
	"pixelbeam/internal/ui"
	"pixelbeam/internal/ui/sim"
)

func prepareUI(f *flags) error {
	f.platform = "sim"
	// Two instances on one PC must not share an identity.
	if f.dataDir == "" && f.httpPort != 0 {
		f.dataDir = fmt.Sprintf("data/%d", f.httpPort)
	}
	return nil
}

func runUI(p *platform.Platform, f flags) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	app := ui.New(ctx, nil)
	o := coreOptions(f)
	o.Decide = app.Decide
	o.Accept = app.Accept
	c, err := core.New(p, o)
	if err != nil {
		return err
	}
	app.SetBackend(c)
	failed := c.Start(ctx)
	if f.peer != "" {
		if _, err := c.AddPeer(ctx, f.peer); err != nil {
			fmt.Fprintln(os.Stderr, "manual peer:", err)
		}
	}
	return sim.Run(ctx, app, failed, f.screenshot)
}
