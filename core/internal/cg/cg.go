// Package cg makes every CoinGecko call the app makes: onchain pool trades, candles, a token's pools, pools many at once,
// token prices now, and the key's usage.
//
// Live calls go through the platform HTTP client (rate limited per host,
// retried on 429 and 5xx, every body saved under its SHA-256).
// The key is sent only as a header, never in a URL, and never logged.
package cg

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"

	"github.com/mide-clp/tare/internal/callctx"
)

// Root is the Pro API host.
const Root = clients.CoinGeckoProRoot

// Network is the onchain network id.
const Network = "solana"

// Getter fetches a URL into out. *clients.Client is one.
type Getter interface {
	GetJSON(ctx context.Context, u string, headers map[string]string, out any) (*clients.Resp, error)
}

// Call is one finished call, reported to the usage hook.
type Call struct {
	Endpoint string // the path template, e.g. /onchain/networks/solana/pools/{pool_address}/trades/range
	URL      string // without credentials
	Hash     string
	At       time.Time
	Err      error
	Wallet   int64 // the report the call was made for (callctx), 0 when none
	Took     time.Duration
}

// Client is the CoinGecko onchain client.
type Client struct {
	get  Getter
	key  func() string
	base string // Root unless set (tests)
	// OnCall, when set, is told about every call (Sources counts them).
	OnCall func(Call)
	// Allow, when set, is asked before every call; its error is returned without calling (a daily ceiling).
	Allow func(ctx context.Context) error

	mu         sync.Mutex
	noAnalyst  bool // a trades/range call was refused for the plan
	callsToday map[string]int
}

// ErrNoAnalyst is returned when the key's plan does not include an
// Analyst-only endpoint. The app records it once and stops asking.
var ErrNoAnalyst = errors.New("coingecko: this key has no Analyst access")

// ErrNotFound is returned for a 404 from a live call.
var ErrNotFound = errors.New("coingecko: not found")

// NewLive is the client for a real key. key is asked before every call, so
// a key file changed while running is picked up.
func NewLive(hc *clients.Client, key func() string) *Client {
	return &Client{get: hc, key: key}
}

// NewWith builds a client on any getter (tests).
func NewWith(g Getter, key func() string) *Client {
	return &Client{get: g, key: key}
}

// SetBase points the client at another host (a fake server).
func (c *Client) SetBase(u string) { c.base = u }

// NoAnalyst reports whether a trades call was refused for the plan.
func (c *Client) NoAnalyst() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.noAnalyst
}

func (c *Client) headers() map[string]string {
	if c.key == nil {
		return nil
	}
	k := c.key()
	if k == "" {
		return nil
	}
	return map[string]string{"x-cg-pro-api-key": k}
}

func (c *Client) do(ctx context.Context, endpoint, path string, q url.Values, out any) (*clients.Resp, error) {
	root := Root
	if c.base != "" {
		root = c.base
	}
	u := root + "/api/v3" + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	if c.Allow != nil {
		if err := c.Allow(ctx); err != nil {
			return nil, err
		}
	}
	start := time.Now()
	r, err := c.get.GetJSON(clients.Fresh(ctx), u, c.headers(), out)
	call := Call{Endpoint: endpoint, URL: clients.SafeURL(u), At: time.Now().UTC(), Err: err, Wallet: callctx.Wallet(ctx), Took: time.Since(start)}
	if r != nil {
		call.Hash = r.Hash
		if r.Status == 401 || r.Status == 403 {
			err = fmt.Errorf("%w (status %d)", ErrNoAnalyst, r.Status)
			call.Err = err
		}
		if r.Status == 404 {
			err = ErrNotFound
		}
	}
	if c.OnCall != nil {
		c.OnCall(call)
	}
	return r, err
}

// stripPrefix turns "solana_ADDR" into "ADDR".
func stripPrefix(id string) string {
	if i := strings.IndexByte(id, '_'); i >= 0 {
		return id[i+1:]
	}
	return id
}
