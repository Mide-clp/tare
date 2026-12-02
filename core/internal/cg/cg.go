// Package cg makes every CoinGecko call the app makes (F1 CoinGecko data
// layer): onchain pool trades, candles, a token's pools, pools many at once,
// token prices now, and the key's usage.
//
// Live calls go through the platform HTTP client (rate limited per host,
// retried on 429 and 5xx, every body saved under its SHA-256). In replay
// mode the same requests are answered from fixture files named by the
// platform's ReplayName scheme, so a recording made live replays unchanged.
// The key is sent only as a header, never in a URL, and never logged.
package cg

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/mide-clp/tare/internal/callctx"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"
)

// Root is the Pro API host.
const Root = clients.CoinGeckoProRoot

// Network is the onchain network id.
const Network = "solana"

// Getter fetches a URL into out. *clients.Client is one; the replay getter
// is another.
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
	Replay   bool
	Wallet   int64 // the report the call was made for (callctx), 0 when none
}

// Client is the CoinGecko onchain client.
type Client struct {
	get    Getter
	key    func() string
	replay bool
	base   string // Root unless set (tests and the synthetic recording)
	// OnCall, when set, is told about every call (Sources counts them).
	OnCall func(Call)
	// Record, when set, receives every successful body with its replay
	// file name (as if called on Root), third-party addresses hashed.
	Record func(name string, body []byte)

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

// NewReplay answers every call from dir.
func NewReplay(dir string) *Client {
	return &Client{get: &replayGetter{hc: &http.Client{Transport: &clients.ReplayTransport{Dir: dir}, Timeout: 15 * time.Second}}, replay: true}
}

// NewWith builds a client on any getter (tests).
func NewWith(g Getter, key func() string, replay bool) *Client {
	return &Client{get: g, key: key, replay: replay}
}

// SetBase points the client at another host (a fake server).
func (c *Client) SetBase(u string) { c.base = u }

// Replaying reports whether calls are answered from fixtures.
func (c *Client) Replaying() bool { return c.replay }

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
	r, err := c.get.GetJSON(clients.Fresh(ctx), u, c.headers(), out)
	call := Call{Endpoint: endpoint, URL: clients.SafeURL(u), At: time.Now().UTC(), Err: err, Replay: c.replay, Wallet: callctx.Wallet(ctx)}
	if r != nil {
		call.Hash = r.Hash
		if r.Status == 401 || r.Status == 403 {
			err = fmt.Errorf("%w (status %d)", ErrNoAnalyst, r.Status)
			call.Err = err
		}
		if r.Status == 404 && !r.Replay {
			err = ErrNotFound
		}
	}
	if c.OnCall != nil {
		c.OnCall(call)
	}
	if c.Record != nil && err == nil && r != nil && !c.replay {
		name := FixtureName(Root + strings.TrimPrefix(u, root))
		c.Record(name, Scrub(r.Body))
	}
	return r, err
}

// replayGetter answers from a ReplayTransport.
type replayGetter struct{ hc *http.Client }

func (g *replayGetter) GetJSON(ctx context.Context, u string, headers map[string]string, out any) (*clients.Resp, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := g.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	sum := sha256.Sum256(b)
	r := &clients.Resp{URL: clients.SafeURL(u), Status: resp.StatusCode, Body: b, Hash: hex.EncodeToString(sum[:]),
		FetchedAt: time.Now().UTC(), Replay: true}
	if resp.StatusCode == http.StatusNotFound {
		return r, fmt.Errorf("%w: %s", clients.ErrNoFixture, resp.Header.Get(clients.ReplayNameHeader))
	}
	if out != nil {
		if err := json.Unmarshal(b, out); err != nil {
			return r, fmt.Errorf("decode replay: %w", err)
		}
	}
	return r, nil
}

// FixtureName is the replay file name for a CoinGecko URL.
func FixtureName(u string) string {
	req, _ := http.NewRequest(http.MethodGet, u, nil)
	return clients.ReplayName(req)
}

// stripPrefix turns "solana_ADDR" into "ADDR".
func stripPrefix(id string) string {
	if i := strings.IndexByte(id, '_'); i >= 0 {
		return id[i+1:]
	}
	return id
}
