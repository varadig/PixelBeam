package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"pixelbeam/internal/core"
	"pixelbeam/internal/platform"
)

var version = "dev"

func coreOptions(f flags) core.Options {
	return core.Options{Version: version, HTTPPort: f.httpPort, DiscoveryPort: f.discoveryPort}
}

func serve(w io.Writer, p *platform.Platform, f flags) error {
	c, err := core.New(p, coreOptions(f))
	if err != nil {
		return err
	}
	warnings(w, append(p.Warnings, c.Warnings...))
	if pin := c.PIN(); pin != "" {
		fmt.Fprintln(w, "PIN:", pin)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	failed := c.Start(ctx)
	defer c.Close()
	if f.peer != "" {
		if _, err := c.AddPeer(ctx, f.peer); err != nil {
			fmt.Fprintln(w, "manual peer:", err)
		}
	}
	port, discoveryPort := c.Ports()
	fmt.Fprintf(w, "%s: %d games, HTTP :%d, discovery :%d/udp\n", c.Name(), len(c.Local()), port, discoveryPort)
	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-failed:
			return err
		case <-c.Peers.Changed:
			list := c.Peers.List()
			fmt.Fprintf(w, "peers (%d):\n", len(list))
			for _, x := range list {
				fmt.Fprintf(w, "  %s  %s  %s/%s  %d games\n", x.Name, x.URL(), x.OS, x.Device, x.Games)
			}
		}
	}
}
