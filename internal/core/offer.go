package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"pixelbeam/internal/discovery"
	"pixelbeam/internal/library"
	"pixelbeam/internal/server"
	"pixelbeam/internal/transfer"
)

// Time the receiver's user has to answer; the sender waits a bit longer.
const answerTime = time.Minute

// onOffer queues the games another device wants to send us.
func (c *Core) onOffer(ctx context.Context, ip string, o server.Offer) ([]string, error) {
	mode := c.Config().AcceptOffers
	if mode == "never" {
		return nil, server.ErrDeclined
	}
	src := transfer.Source{URL: "http://" + net.JoinHostPort(ip, strconv.Itoa(o.Port)), PIN: o.PIN, Saves: c.savesWithGames(o.Saves)}
	// Titles and file lists come from the sender's own library, not the offer.
	theirs, err := RemoteGames(ctx, src)
	if err != nil {
		return nil, err
	}
	owned := map[string]bool{}
	for _, g := range c.Local() {
		owned[Key(g)] = true
	}
	games := slices.DeleteFunc(theirs, func(g library.Game) bool { return !slices.Contains(o.Games, g.ID) || owned[Key(g)] })
	if len(games) == 0 {
		return []string{}, nil
	}

	c.mu.Lock()
	trusted := c.trusted[ip]
	c.mu.Unlock()
	if mode != "always" && !trusted {
		ctx, cancel := context.WithTimeout(ctx, answerTime)
		defer cancel()
		if c.o.Accept == nil || !c.o.Accept(ctx, o.Name, games, src.Saves) {
			return nil, server.ErrDeclined
		}
		c.mu.Lock()
		c.trusted[ip] = true
		c.mu.Unlock()
	}
	ids := make([]string, len(games))
	for i, g := range games {
		c.Queue.Add(src, g)
		ids[i] = g.ID
	}
	return ids, nil
}

// Send offers our games to a peer and returns how many it will take. pin is the
// peer's.
func (c *Core) Send(ctx context.Context, peer discovery.Peer, pin string, ids []string) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, answerTime+15*time.Second)
	defer cancel()
	port, _ := c.Ports()
	body, err := json.Marshal(server.Offer{Name: c.Name(), Port: port, PIN: c.PIN(), Games: ids, Saves: c.savesWithGames(false)})
	if err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, peer.URL()+"/api/offer", bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	if pin != "" {
		req.Header.Set(server.PinHeader, pin)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusForbidden:
		return 0, server.ErrDeclined
	case http.StatusUnauthorized:
		return 0, ErrPIN
	case http.StatusNotFound, http.StatusMethodNotAllowed:
		return 0, errors.New("update PixelBeam on the other device")
	default:
		return 0, fmt.Errorf("the other device answered: %s", res.Status)
	}
	var reply server.OfferReply
	if err := json.NewDecoder(res.Body).Decode(&reply); err != nil {
		return 0, err
	}
	u, err := url.Parse(peer.URL())
	if err != nil {
		return 0, err
	}
	c.server.Expect(u.Hostname(), reply.Accepted)
	return len(reply.Accepted), nil
}

func (c *Core) Uploads() []server.Upload { return c.server.Uploads() }
