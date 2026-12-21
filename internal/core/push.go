package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strconv"
	"time"

	"pixelbeam/internal/discovery"
	"pixelbeam/internal/saves"
	"pixelbeam/internal/server"
	"pixelbeam/internal/transfer"
)

var errNoPush = errors.New("the other device only fetches saves")

// idleBody gives up on a transfer that has stopped moving.
type idleBody struct {
	io.ReadCloser
	timer  *time.Timer
	cancel context.CancelFunc
}

func (b idleBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if n > 0 {
		b.timer.Reset(saveIdle)
	}
	return n, err
}

func (b idleBody) Close() error {
	b.timer.Stop()
	defer b.cancel()
	return b.ReadCloser.Close()
}

func getIdle(ctx context.Context, src transfer.Source, path string) (body io.ReadCloser, err error) {
	for range tries {
		ctx2, cancel := context.WithCancel(ctx)
		timer := time.AfterFunc(saveIdle, cancel)
		if body, err = get(ctx2, src, path); err == nil {
			return idleBody{body, timer, cancel}, nil
		}
		timer.Stop()
		cancel()
		if ctx.Err() != nil {
			break
		}
	}
	return nil, err
}

type movingReader struct {
	io.Reader
	moved func(int)
}

func (r movingReader) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	r.moved(n)
	return n, err
}

// post sends a request and decodes the answer into out. moved is told of the
// bytes of the body as they leave.
func post(ctx context.Context, url, kind, pin string, idle time.Duration, body io.Reader, out any) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	timer := time.AfterFunc(idle, cancel)
	defer timer.Stop()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, movingReader{body, func(int) { timer.Reset(idle) }})
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", kind)
	if pin != "" {
		req.Header.Set(server.PinHeader, pin)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
		return json.NewDecoder(res.Body).Decode(out)
	case http.StatusForbidden:
		return server.ErrDeclined
	case http.StatusUnauthorized:
		return ErrPIN
	case http.StatusNotFound, http.StatusMethodNotAllowed:
		return errNoPush
	default:
		return fmt.Errorf("the other device answered: %s", res.Status)
	}
}

// pushSaves uploads the saves, game by game, so that what has arrived stays.
func (c *Core) pushSaves(ctx context.Context, peer discovery.Peer, pin string, sets []saves.Set) (server.SaveResult, error) {
	var out server.SaveResult
	b := c.saveBox()
	if b == nil {
		return out, errors.New("saves are not kept here")
	}
	offer, err := json.Marshal(server.SaveOffer{ID: c.id, Name: c.Name(), Sets: sets})
	if err != nil {
		return out, err
	}
	var accepted server.PushReply
	err = post(ctx, peer.URL()+"/api/savepush", "application/json", pin, answerTime+time.Minute, bytes.NewReader(offer), &accepted)
	if err != nil {
		return out, err
	}
	if len(accepted.Want) != len(sets) {
		return out, errors.New("bad data from the other device")
	}
	for i, s := range sets {
		want, final := accepted.Want[i], i == len(sets)-1
		done := c.copyingSet(s)
		if len(want) == 0 && !final {
			out.Same++
			done()
			continue
		}
		var res server.SaveResult
		for range tries {
			res, err = c.pushSet(ctx, b, peer, pin, server.SetPush{ID: c.id, Name: c.Name(), Set: s, Final: final}, want)
			if err == nil || ctx.Err() != nil || errors.Is(err, server.ErrDeclined) || errors.Is(err, ErrPIN) {
				break
			}
		}
		if err != nil {
			return out, fmt.Errorf("%s: %w", s.Name, err)
		}
		done()
		out.Written += res.Written
		out.Same += res.Same
		out.Failed = append(out.Failed, res.Failed...)
	}
	return out, nil
}

func (c *Core) pushSet(ctx context.Context, b *saves.Box, peer discovery.Peer, pin string, p server.SetPush, want []int) (server.SaveResult, error) {
	var res server.SaveResult
	read, write := io.Pipe()
	defer read.Close()
	body := multipart.NewWriter(write)
	go func() {
		write.CloseWithError(func() error {
			head, err := body.CreateFormField("set")
			if err != nil {
				return err
			}
			if err := json.NewEncoder(head).Encode(p); err != nil {
				return err
			}
			for _, i := range want {
				if i < 0 || i >= len(p.Set.Files) {
					return errors.New("bad data from the other device")
				}
				f := p.Set.Files[i]
				content, ok := b.Open(p.Set, f.Core, f.Suffix)
				if !ok {
					continue
				}
				part, err := body.CreateFormFile("file", strconv.Itoa(i))
				if err == nil {
					_, err = io.Copy(part, movingReader{content, c.saveSent})
				}
				content.Close()
				if err != nil {
					return err
				}
			}
			return body.Close()
		}())
	}()
	err := post(ctx, peer.URL()+"/api/savepush/set", "multipart/mixed; boundary="+body.Boundary(), pin, saveIdle, read, &res)
	return res, err
}

// pushes is the receiving side.
type pushes struct{ c *Core }

// allowed returns the box, and the folder of the sender in a server's store.
func (p pushes) allowed(id, name string) (*saves.Box, string, bool) {
	b := p.c.saveBox()
	if b == nil {
		return nil, "", false
	}
	p.c.mu.Lock()
	store := p.c.store
	p.c.mu.Unlock()
	if store == nil {
		return b, "", false
	}
	return b, saves.Claim(*store, name, id), true
}

func (p pushes) Accept(ctx context.Context, ip string, o server.SaveOffer) (server.PushReply, error) {
	var out server.PushReply
	c := p.c
	b, device, kept := p.allowed(o.ID, o.Name)
	if b == nil {
		return out, server.ErrDeclined
	}
	if !kept {
		mode := c.Config().AcceptOffers
		if mode == "never" {
			return out, server.ErrDeclined
		}
		c.mu.Lock()
		trusted := c.trusted[ip]
		c.mu.Unlock()
		if mode != "always" && !trusted {
			ctx, cancel := context.WithTimeout(ctx, answerTime)
			defer cancel()
			if c.o.AcceptSaves == nil || !c.o.AcceptSaves(ctx, o.Name, o.Sets) {
				return out, server.ErrDeclined
			}
		}
		c.mu.Lock()
		c.trusted[ip] = true
		delete(c.pushed, ip)
		c.mu.Unlock()
	}
	for _, s := range o.Sets {
		s.Device = device
		out.Want = append(out.Want, b.Wanted(s))
	}
	return out, nil
}

func (p pushes) Take(_ context.Context, ip string, in server.SetPush, fetch func(int) (io.ReadCloser, error)) (server.SaveResult, error) {
	var res server.SaveResult
	c := p.c
	b, device, kept := p.allowed(in.ID, in.Name)
	if b == nil {
		return res, server.ErrDeclined
	}
	if !kept {
		mode := c.Config().AcceptOffers
		c.mu.Lock()
		trusted := c.trusted[ip]
		c.mu.Unlock()
		if mode == "never" || (mode != "always" && !trusted) {
			return res, server.ErrDeclined
		}
	}
	s := in.Set
	s.Device = device
	c.saving.Lock()
	defer c.saving.Unlock()
	defer c.copying(true, []saves.Set{s})()
	done := c.copyingSet(s)
	changed, err := b.Put(s, func(f saves.File) (io.ReadCloser, error) {
		for i, x := range s.Files {
			if x == f {
				body, err := fetch(i)
				if err != nil {
					return nil, err
				}
				return countedBody{body, func(n int) { c.addSaveBytes(n, true) }}, nil
			}
		}
		return nil, errors.New("the save did not arrive")
	})
	done()
	switch {
	case err != nil:
		res.Failed = append(res.Failed, s.Name+": "+err.Error())
	case changed:
		res.Written = 1
	default:
		res.Same = 1
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	total := c.pushed[ip]
	total.Written += res.Written
	total.Same += res.Same
	total.Failed = append(total.Failed, res.Failed...)
	if c.pushed == nil {
		c.pushed = map[string]server.SaveResult{}
	}
	if in.Final {
		delete(c.pushed, ip)
		c.status.Offered, c.status.Last = c.status.Offered+1, total
	} else {
		c.pushed[ip] = total
	}
	return res, nil
}
