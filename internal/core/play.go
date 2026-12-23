package core

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"pixelbeam/internal/bt"
	"pixelbeam/internal/discovery"
	"pixelbeam/internal/library"
	"pixelbeam/internal/netplay"
	"pixelbeam/internal/server"
	"pixelbeam/internal/transfer"
)

const (
	playInfoTime = 15 * time.Second
	// Time the other side has to read a game before it asks its user.
	hashTime = 45 * time.Second
	// Time the host has to load the game before the guest gives up.
	hostTime = time.Minute

	inviteFile = "invite.json"
)

var ErrOldPeer = errors.New("update PixelBeam on the other device")

// Invitation is what the user of the invited device is asked about. It is a
// file between programs: see SaveInvite.
type Invitation struct {
	From    string    `json:"from"`
	IP      string    `json:"ip"`
	Port    int       `json:"port"`
	PIN     string    `json:"pin,omitempty"`
	Token   string    `json:"token"`
	GameKey string    `json:"game"`
	Title   string    `json:"title"`
	System  string    `json:"system"`
	Core    string    `json:"core"`
	Expires time.Time `json:"expires"`
}

type playing struct{ c *Core }

func (p playing) PlayInfo() server.PlayInfo {
	return server.PlayInfo{Cores: p.c.o.Play.Installed(), Bits: strconv.IntSize}
}

func (c *Core) gameByKey(key string) (library.Game, bool) {
	local := c.Local()
	i := slices.IndexFunc(local, func(g library.Game) bool { return Key(g) == key })
	if i < 0 {
		return library.Game{}, false
	}
	return local[i], true
}

func (p playing) Invited(ctx context.Context, ip string, v server.Invite) error {
	c := p.c
	if c.o.OnInvite == nil || bt.Is(ip) || v.Port < 1 || v.Port > 65535 || v.Token == "" {
		return server.ErrDeclined
	}
	g, ok := c.gameByKey(v.Game)
	if !ok {
		return server.ErrNoGame
	}
	if installed := c.o.Play.Installed(); !slices.Contains(netplay.Common(g.System, installed, installed), v.Core) {
		return fmt.Errorf("no such core: %s", v.Core)
	}
	sum, err := gameHash(ctx, g)
	if err != nil {
		return err
	}
	if sum != v.SHA256 {
		return server.ErrOtherGame
	}
	return c.o.OnInvite(Invitation{
		From: v.Name, IP: ip, Port: v.Port, PIN: v.PIN, Token: v.Token,
		GameKey: v.Game, Title: g.Title, System: g.System, Core: v.Core, Expires: time.Now().Add(answerTime),
	})
}

// Answered hands the reply of the invited device to the Invite that waits.
func (p playing) Answered(a server.Answer) error {
	p.c.mu.Lock()
	ch := p.c.waits[a.Token]
	p.c.mu.Unlock()
	if ch == nil {
		return server.ErrNoInvite
	}
	select {
	case ch <- a.Yes:
	default:
	}
	return nil
}

func (c *Core) session(host string, g library.Game, core string) netplay.Session {
	return netplay.Session{Host: host, Core: core, ROM: romPath(g), Folder: g.Folder, Name: c.Name()}
}

// Session is what to start once an invitation is accepted.
func (c *Core) Session(inv Invitation) (netplay.Session, error) {
	g, ok := c.gameByKey(inv.GameKey)
	if !ok {
		return netplay.Session{}, server.ErrNoGame
	}
	return c.session(inv.IP, g, inv.Core), nil
}

func romPath(g library.Game) string {
	return filepath.Join(g.Dir, filepath.FromSlash(g.Files[0].Path))
}

func gameHash(ctx context.Context, g library.Game) (string, error) {
	f, err := os.Open(romPath(g))
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	buf := make([]byte, 1<<20)
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		n, err := f.Read(buf)
		h.Write(buf[:n])
		if err == io.EOF {
			return hex.EncodeToString(h.Sum(nil)), nil
		}
		if err != nil {
			return "", err
		}
	}
}

// SaveInvite leaves the invitation for the program that is about to open.
func (c *Core) SaveInvite(inv Invitation) error {
	data, err := json.Marshal(inv)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(c.Platform.DataDir, inviteFile), data, 0o600)
}

func (c *Core) DropInvite() { os.Remove(filepath.Join(c.Platform.DataDir, inviteFile)) }

// PendingInvite takes the invitation left by SaveInvite, if it is still open.
func (c *Core) PendingInvite() (Invitation, bool) {
	file := filepath.Join(c.Platform.DataDir, inviteFile)
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return Invitation{}, false
	}
	os.Remove(file)
	var inv Invitation
	if err != nil || json.Unmarshal(data, &inv) != nil || time.Now().After(inv.Expires) || inv.Port < 1 || inv.Token == "" {
		return Invitation{}, false
	}
	return inv, true
}

// Answer tells the inviting device what the user said.
func (c *Core) Answer(ctx context.Context, inv Invitation, yes bool) error {
	body, err := json.Marshal(server.Answer{Token: inv.Token, Yes: yes})
	if err != nil {
		return err
	}
	src := transfer.Source{URL: "http://" + net.JoinHostPort(inv.IP, strconv.Itoa(inv.Port)), PIN: inv.PIN}
	ctx, cancel := context.WithTimeout(ctx, playInfoTime)
	defer cancel()
	res, err := c.playCall(ctx, http.MethodPost, "/api/play/answer", src, body)
	if err == nil {
		res.Body.Close()
	}
	return err
}

// SetOnInvite replaces who is told of invitations, for the background service.
func (c *Core) SetOnInvite(f func(Invitation) error) {
	c.mu.Lock()
	c.o.OnInvite = f
	c.mu.Unlock()
}

// CanPlay tells whether to offer playing together with a peer.
func (c *Core) CanPlay(p discovery.Peer) bool {
	return c.o.Play != nil && !p.Bluetooth() && (netplay.Supported(p.OS) || p.OS == c.Platform.OS.ID)
}

// CanBackground tells whether the invitations can also be taken in the background.
func (c *Core) CanBackground() bool { return c.o.Play != nil && c.o.Play.CanWake() }

// PlayCores lists the cores both sides have.
func (c *Core) PlayCores(ctx context.Context, src transfer.Source) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, playInfoTime)
	defer cancel()
	res, err := c.playCall(ctx, http.MethodGet, "/api/play", src, nil)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var info server.PlayInfo
	if err := json.NewDecoder(res.Body).Decode(&info); err != nil {
		return nil, err
	}
	mine := c.o.Play.Installed()
	shared := slices.DeleteFunc(mine, func(x string) bool { return !slices.Contains(info.Cores, x) })
	return netplay.SameBits(shared, strconv.IntSize, info.Bits), nil
}

func token() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// Invite asks the peer to play, waits for its user's answer and returns what to
// start once it was yes.
func (c *Core) Invite(ctx context.Context, src transfer.Source, g library.Game, core string) (netplay.Session, error) {
	var none netplay.Session
	sum, err := gameHash(ctx, g)
	if err != nil {
		return none, err
	}
	tok, answer := token(), make(chan bool, 1)
	c.mu.Lock()
	c.waits[tok] = answer
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.waits, tok)
		c.mu.Unlock()
	}()
	port, _ := c.Ports()
	body, err := json.Marshal(server.Invite{Name: c.Name(), Game: Key(g), SHA256: sum, Core: core, Port: port, PIN: c.PIN(), Token: tok})
	if err != nil {
		return none, err
	}
	rctx, cancel := context.WithTimeout(ctx, hashTime)
	res, err := c.playCall(rctx, http.MethodPost, "/api/play", src, body)
	cancel()
	if err != nil {
		return none, err
	}
	res.Body.Close()
	select {
	case yes := <-answer:
		if !yes {
			return none, server.ErrDeclined
		}
		return c.session("", g, core), nil
	case <-time.After(answerTime + playInfoTime):
		return none, errors.New("no answer")
	case <-ctx.Done():
		return none, ctx.Err()
	}
}

// playCall returns only successful answers.
func (c *Core) playCall(ctx context.Context, method, path string, src transfer.Source, body []byte) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, src.URL+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if src.PIN != "" {
		req.Header.Set(server.PinHeader, src.PIN)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		var u *url.Error
		if errors.As(err, &u) {
			err = u.Err
		}
		return nil, err
	}
	if res.StatusCode == http.StatusOK {
		return res, nil
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusForbidden:
		return nil, server.ErrDeclined
	case http.StatusUnauthorized:
		return nil, ErrPIN
	case http.StatusNotFound, http.StatusMethodNotAllowed:
		return nil, ErrOldPeer
	case http.StatusGone:
		return nil, server.ErrNoGame
	case http.StatusConflict:
		return nil, server.ErrOtherGame
	case http.StatusLocked:
		return nil, server.ErrBusy
	}
	return nil, fmt.Errorf("the other device answered: %s", res.Status)
}

// WaitHost returns when the host's RetroArch accepts connections: it tries only
// once itself.
func (c *Core) WaitHost(ctx context.Context, s netplay.Session) error {
	ctx, cancel := context.WithTimeout(ctx, hostTime)
	defer cancel()
	return waitPort(ctx, net.JoinHostPort(s.Host, strconv.Itoa(netplay.Port)))
}

func waitPort(ctx context.Context, addr string) error {
	d := net.Dialer{Timeout: 2 * time.Second}
	for {
		conn, err := d.DialContext(ctx, "tcp", addr)
		if err == nil {
			return conn.Close()
		}
		select {
		case <-ctx.Done():
			return errors.New("the other device did not start the game")
		case <-time.After(500 * time.Millisecond):
		}
	}
}
