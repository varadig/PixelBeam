package bt

import (
	"context"
	"io"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// TCP stands in for RFCOMM; what matters is that one connection is enough.
func TestRequestsShareOneConnection(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	release := make(chan struct{})
	srv := &http.Server{Protocols: Protocols(), Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slow" {
			w.(http.Flusher).Flush()
			<-release
		}
		io.WriteString(w, "ok")
	})}
	go srv.Serve(ln)
	defer srv.Close()

	var dials atomic.Int32
	client := &http.Client{Timeout: 5 * time.Second, Transport: transport(func(ctx context.Context, host string) (net.Conn, error) {
		if host != "001122334455.bt" {
			t.Errorf("dialled %q", host)
		}
		dials.Add(1)
		time.Sleep(50 * time.Millisecond)
		return (&net.Dialer{}).DialContext(ctx, "tcp", ln.Addr().String())
	})}
	get := func(path string) *http.Response {
		res, err := client.Get("http://001122334455.bt:47801" + path)
		if err != nil {
			t.Error(err)
			return nil
		}
		return res
	}

	// Simultaneous first requests must not dial twice.
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if res := get("/"); res != nil {
				res.Body.Close()
			}
		})
	}
	wg.Wait()

	// A running download does not block the other requests.
	slow := get("/slow")
	if res := get("/"); res != nil {
		if body, _ := io.ReadAll(res.Body); string(body) != "ok" || res.ProtoMajor != 2 {
			t.Errorf("%q over HTTP/%d", body, res.ProtoMajor)
		}
		res.Body.Close()
	}
	close(release)
	if slow != nil {
		slow.Body.Close()
	}
	if n := dials.Load(); n != 1 {
		t.Errorf("%d connections", n)
	}
}

func TestRetry(t *testing.T) {
	retryDelay = time.Millisecond
	for _, c := range []struct {
		err   error
		fails int
		want  int
	}{{syscall.EBUSY, 2, 3}, {syscall.EBUSY, 9, 10}, {syscall.ENOSYS, 9, 4}, {syscall.EHOSTDOWN, 9, 1}} {
		calls := 0
		retry(context.Background(), func() (net.Conn, error) {
			if calls++; calls <= c.fails {
				return nil, &net.OpError{Op: "dial", Err: c.err}
			}
			return nil, nil
		})
		if calls != c.want {
			t.Errorf("%v: %d attempts, want %d", c.err, calls, c.want)
		}
	}
}
