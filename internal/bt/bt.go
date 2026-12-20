// Package bt carries the HTTP API over Bluetooth RFCOMM, for devices that share
// no network. A peer is addressed by the host name "<address>.bt".
package bt

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	suffix      = ".bt"
	// A connect takes up to 10 s; now and then one hangs and the next succeeds.
	attemptTimeout = 12 * time.Second
	DialTimeout    = 35 * time.Second
)

var ErrUnsupported = errors.New("Bluetooth is not available on this device")

// Is reports whether host names a Bluetooth peer.
func Is(host string) bool { return strings.HasSuffix(host, suffix) }

// Protocols of the server: the peers speak HTTP/2 without TLS.
func Protocols() *http.Protocols {
	p := new(http.Protocols)
	p.SetHTTP1(true)
	p.SetUnencryptedHTTP2(true)
	return p
}

type router struct{ lan, bt http.RoundTripper }

func (r router) RoundTrip(req *http.Request) (*http.Response, error) {
	if Is(req.URL.Hostname()) {
		return r.bt.RoundTrip(req)
	}
	return r.lan.RoundTrip(req)
}

// transport multiplexes every request to a peer over a single connection:
// RFCOMM allows only one per channel between two devices.
func transport(dial func(ctx context.Context, host string) (net.Conn, error)) *http.Transport {
	p := new(http.Protocols)
	p.SetUnencryptedHTTP2(true)
	return &http.Transport{
		Protocols:       p,
		MaxConnsPerHost: 1,
		IdleConnTimeout: 30 * time.Second,
		// A dead connection has to be closed, or it blocks the next one.
		HTTP2: &http.HTTP2Config{SendPingTimeout: 15 * time.Second, PingTimeout: 20 * time.Second},
		DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
			host, _, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			ctx, cancel := context.WithTimeout(ctx, DialTimeout)
			defer cancel()
			return retry(ctx, func() (net.Conn, error) {
				ctx, cancel := context.WithTimeout(ctx, attemptTimeout)
				defer cancel()
				return dial(ctx, host)
			})
		},
	}
}

var retryDelay = time.Second

// While the previous connection is still being torn down an attempt may fail
// with "busy", "refused" or "function not implemented". An absent device will
// not get better. "Busy" can last for the 20 s the kernel waits for a silent
// device to confirm a disconnect, so it is retried until ctx is done.
func retry(ctx context.Context, dial func() (net.Conn, error)) (net.Conn, error) {
	for attempt := 1; ; attempt++ {
		c, err := dial()
		if err == nil || errors.Is(err, syscall.EHOSTDOWN) || (attempt >= 4 && !errors.Is(err, syscall.EBUSY)) {
			return c, err
		}
		select {
		case <-ctx.Done():
			return nil, err
		case <-time.After(retryDelay):
		}
	}
}

// Install makes http.DefaultTransport reach Bluetooth peers too.
var Install = sync.OnceFunc(func() {
	http.DefaultTransport = router{http.DefaultTransport, transport(dial)}
})
