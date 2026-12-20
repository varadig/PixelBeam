package discovery

import (
	"context"
	"net"
	"syscall"
	"time"
)

// Run broadcasts our beacon and collects the others' until ctx is done.
func Run(ctx context.Context, port int, self func() Beacon, r *Registry) error {
	// Several instances on one machine have to share the port.
	lc := net.ListenConfig{Control: func(_, _ string, c syscall.RawConn) error {
		var opt error
		if err := c.Control(func(fd uintptr) { opt = reuseAddr(fd) }); err != nil {
			return err
		}
		return opt
	}}
	pc, err := lc.ListenPacket(ctx, "udp4", (&net.UDPAddr{Port: port}).String())
	if err != nil {
		return err
	}
	defer pc.Close()

	go func() {
		buf := make([]byte, maxMessage+1)
		for {
			n, from, err := pc.ReadFrom(buf)
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				time.Sleep(100 * time.Millisecond)
				continue
			}
			r.Handle(buf[:n], from.(*net.UDPAddr).IP.String())
		}
	}()

	tick := time.NewTicker(Interval)
	defer tick.Stop()
	for {
		data, err := self().Encode()
		if err != nil {
			return err
		}
		// Sending fails while Wi-Fi is down; the next round retries.
		for _, ip := range targets() {
			pc.WriteTo(data, &net.UDPAddr{IP: ip, Port: port})
		}
		r.Expire()
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
	}
}

// targets is the limited broadcast address plus the directed one of every
// interface.
func targets() []net.IP {
	out := []net.IP{net.IPv4bcast}
	ifaces, _ := net.Interfaces()
	for _, i := range ifaces {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagBroadcast == 0 {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok {
				if b := directed(n); b != nil {
					out = append(out, b)
				}
			}
		}
	}
	return out
}

func directed(n *net.IPNet) net.IP {
	ip := n.IP.To4()
	if ip == nil || len(n.Mask) < net.IPv4len {
		return nil
	}
	mask := n.Mask[len(n.Mask)-net.IPv4len:]
	out := make(net.IP, net.IPv4len)
	for i := range out {
		out[i] = ip[i] | ^mask[i]
	}
	return out
}
