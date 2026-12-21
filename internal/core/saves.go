package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"pixelbeam/internal/discovery"
	"pixelbeam/internal/library"
	"pixelbeam/internal/platform"
	"pixelbeam/internal/saves"
	"pixelbeam/internal/server"
	"pixelbeam/internal/transfer"
)

const (
	// For receivers that fetch the saves themselves.
	saveTime = 30 * time.Minute
	// A copy this long without a byte is stuck.
	saveIdle = 2 * time.Minute
	tries    = 3
)

var errNoSaves = errors.New("the other device does not keep saves, or needs an update")

// SaveStatus follows the copying of saves, in either direction.
type SaveStatus struct {
	Active      bool
	Incoming    bool
	Done, Total int64
	Name        string // the game being copied
	Speed       int64  // bytes per second
	// Offered counts the finished batches another device sent; Last is the
	// result of the newest one.
	Offered int
	Last    server.SaveResult
}

func (c *Core) SaveStatus() SaveStatus {
	c.mu.Lock()
	defer c.mu.Unlock()
	st := c.status
	if d := time.Since(c.copyStart).Seconds(); st.Active && d >= 1 {
		st.Speed = int64(float64(c.copied) / d)
	}
	return st
}

func setSize(s saves.Set) (n int64) {
	for _, f := range s.Files {
		n += f.Size
	}
	return n
}

// copyingSet names the game being copied; the returned function counts it whole,
// including what did not have to be copied.
func (c *Core) copyingSet(s saves.Set) func() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.status.Name = s.Name
	before := c.status.Done
	return func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.status.Done = min(max(c.status.Done, before+setSize(s)), c.status.Total)
	}
}

// copying starts counting a batch; the returned function ends it.
func (c *Core) copying(incoming bool, sets []saves.Set) func() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.copies == 0 {
		c.status.Done, c.status.Total, c.status.Name = 0, 0, ""
		c.copyStart, c.copied = time.Now(), 0
	}
	c.copies++
	c.status.Active, c.status.Incoming = true, incoming
	for _, s := range sets {
		for _, f := range s.Files {
			c.status.Total += f.Size
		}
	}
	return func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.copies--
		c.status.Active = c.copies > 0
	}
}

func (c *Core) addSaveBytes(n int, incoming bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.status.Active && c.status.Incoming == incoming {
		c.status.Done = min(c.status.Done+int64(n), c.status.Total)
		c.copied += int64(n)
	}
}

func (c *Core) saveSent(n int) { c.addSaveBytes(n, false) }

type countedBody struct {
	io.ReadCloser
	add func(int)
}

func (b countedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	b.add(n)
	return n, err
}

// SetSaveStore makes this a server's box: saves of any game, kept in dir. An
// empty dir keeps none.
func (c *Core) SetSaveStore(dir string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.store = &dir
}

func (c *Core) saveBox() *saves.Box {
	c.mu.Lock()
	store, games := c.store, c.local
	c.mu.Unlock()
	if store != nil {
		if *store == "" {
			return nil
		}
		return saves.Store(*store)
	}
	p := c.Platform
	expand := func(dir string) string {
		if dir == "" || strings.HasPrefix(dir, "{romDir}") {
			return dir
		}
		return platform.Expand(c.env(), dir)
	}
	b := saves.Device(games, expand(p.OS.Paths.Saves), expand(p.OS.Paths.States), filepath.Join(p.DataDir, "save-history"))
	b.Pickles(p.OS.Paths.Pickles)
	return b
}

// LocalSaves lists the current saves of this device.
func (c *Core) LocalSaves() []saves.Set {
	b := c.saveBox()
	if b == nil {
		return nil
	}
	return slices.DeleteFunc(b.List(), func(s saves.Set) bool { return s.Version != "" })
}

func get(ctx context.Context, src transfer.Source, path string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, src.URL+path, nil)
	if err != nil {
		return nil, err
	}
	if src.PIN != "" {
		req.Header.Set(server.PinHeader, src.PIN)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	switch res.StatusCode {
	case http.StatusOK:
		return res.Body, nil
	case http.StatusUnauthorized:
		err = ErrPIN
	case http.StatusForbidden, http.StatusMethodNotAllowed:
		err = errNoSaves
	case http.StatusNotFound:
		if path == "/api/saves" {
			err = errNoSaves
		} else {
			err = errors.New("the save is gone on the other device")
		}
	default:
		err = fmt.Errorf("the other device answered: %s", res.Status)
	}
	res.Body.Close()
	return nil, err
}

// RemoteSaves lists a peer's saves, older versions included.
func (c *Core) RemoteSaves(ctx context.Context, src transfer.Source) ([]saves.Set, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	body, err := get(ctx, src, "/api/saves")
	if err != nil {
		return nil, err
	}
	defer body.Close()
	var sets []saves.Set
	if err := json.NewDecoder(body).Decode(&sets); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(sets, func(s saves.Set) bool { return s.Name == "" || len(s.Files) == 0 }), nil
}

func (c *Core) put(ctx context.Context, b *saves.Box, src transfer.Source, sets []saves.Set) server.SaveResult {
	var res server.SaveResult
	defer c.copying(true, sets)()
	for _, s := range sets {
		done := c.copyingSet(s)
		changed, err := b.Put(s, func(f saves.File) (io.ReadCloser, error) {
			q := url.Values{"device": {s.Device}, "system": {s.System}, "name": {s.Name}, "version": {s.Version}, "core": {f.Core}, "suffix": {f.Suffix}}
			body, err := getIdle(ctx, src, "/api/savefile?"+q.Encode())
			if err != nil {
				return nil, err
			}
			return countedBody{body, func(n int) { c.addSaveBytes(n, true) }}, nil
		})
		done()
		switch {
		case err != nil:
			res.Failed = append(res.Failed, s.Name+": "+err.Error())
		case changed:
			res.Written++
		default:
			res.Same++
		}
	}
	return res
}

// FetchSaves takes saves listed by RemoteSaves.
func (c *Core) FetchSaves(ctx context.Context, src transfer.Source, sets []saves.Set) (server.SaveResult, error) {
	b := c.saveBox()
	if b == nil {
		return server.SaveResult{}, errors.New("saves are not kept here")
	}
	c.saving.Lock()
	defer c.saving.Unlock()
	return c.put(ctx, b, src, sets), nil
}

// savesWithGames: a server keeps saves apart by device, not beside games.
func (c *Core) savesWithGames(asked bool) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.store == nil && (asked || c.cfg.SavesWithGames)
}

// gameSaves takes the saves of a downloaded game, unless there are some here
// already, and returns the note for the queue.
func (c *Core) gameSaves(ctx context.Context, src transfer.Source, g library.Game) string {
	sets, err := c.RemoteSaves(ctx, src)
	if err != nil {
		return err.Error()
	}
	name := saves.Name(g)
	i := slices.IndexFunc(sets, func(s saves.Set) bool {
		return s.Device == "" && s.Version == "" && s.System == g.System && strings.EqualFold(s.Name, name)
	})
	b := c.saveBox()
	if i < 0 || b == nil {
		return ""
	}
	c.saving.Lock()
	defer c.saving.Unlock()
	if b.Has(g.System, name) {
		return transfer.SavesKept
	}
	if res := c.put(ctx, b, src, sets[i:i+1]); len(res.Failed) > 0 {
		return res.Failed[0]
	}
	return transfer.SavesCopied
}

// onSaves takes the saves another device wants to send us.
func (c *Core) onSaves(ctx context.Context, ip string, o server.SaveOffer) (server.SaveResult, error) {
	var none server.SaveResult
	b := c.saveBox()
	if b == nil {
		return none, server.ErrDeclined
	}
	src := transfer.Source{URL: "http://" + net.JoinHostPort(ip, strconv.Itoa(o.Port)), PIN: o.PIN}
	c.mu.Lock()
	ask := c.store == nil && !c.trusted[ip]
	c.mu.Unlock()
	if mode := c.Config().AcceptOffers; c.store == nil {
		if mode == "never" {
			return none, server.ErrDeclined
		}
		ask = ask && mode != "always"
	}
	if ask {
		ctx, cancel := context.WithTimeout(ctx, answerTime)
		defer cancel()
		if c.o.AcceptSaves == nil || !c.o.AcceptSaves(ctx, o.Name, o.Sets) {
			return none, server.ErrDeclined
		}
		c.mu.Lock()
		c.trusted[ip] = true
		c.mu.Unlock()
	}
	c.saving.Lock()
	defer c.saving.Unlock()
	c.mu.Lock()
	store := c.store
	c.mu.Unlock()
	device := ""
	if store != nil {
		device = saves.Claim(*store, o.Name, o.ID)
	}
	for i := range o.Sets {
		o.Sets[i].Device = device
	}
	res := c.put(ctx, b, src, o.Sets)
	c.mu.Lock()
	c.status.Offered, c.status.Last = c.status.Offered+1, res
	c.mu.Unlock()
	return res, nil
}

// SendSaves offers our saves to a peer and waits until it has them.
func (c *Core) SendSaves(ctx context.Context, peer discovery.Peer, pin string, sets []saves.Set) (server.SaveResult, error) {
	defer c.copying(false, sets)()
	out, err := c.pushSaves(ctx, peer, pin, sets)
	if !errors.Is(err, errNoPush) {
		return out, err
	}
	ctx, cancel := context.WithTimeout(ctx, answerTime+saveTime)
	defer cancel()
	port, _ := c.Ports()
	body, err := json.Marshal(server.SaveOffer{ID: c.id, Name: c.Name(), Port: port, PIN: c.PIN(), Sets: sets})
	if err != nil {
		return out, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, peer.URL()+"/api/saveoffer", bytes.NewReader(body))
	if err != nil {
		return out, err
	}
	req.Header.Set("Content-Type", "application/json")
	if pin != "" {
		req.Header.Set(server.PinHeader, pin)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return out, err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusForbidden:
		return out, server.ErrDeclined
	case http.StatusUnauthorized:
		return out, ErrPIN
	case http.StatusNotFound, http.StatusMethodNotAllowed:
		return out, errNoSaves
	default:
		return out, fmt.Errorf("the other device answered: %s", res.Status)
	}
	return out, json.NewDecoder(res.Body).Decode(&out)
}
