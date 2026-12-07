// Package jupiter asks Jupiter's free quote API for the route and the price
// impact of a trade of a given size. Nothing is sent: a quote only.
//
// The price impact is measured, not taken from Jupiter's own field (which
// rounds small trades to 0): the rate the size gets against the rate of a
// small reference trade on the same route at the same moment.
package jupiter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"
)

// SOL is wrapped SOL's mint, the side every quote is sized in.
const SOL = "So11111111111111111111111111111111111111112"

// Root is the quote API.
const Root = "https://lite-api.jup.ag/swap/v1/quote"

// RefSOL is the reference trade's size.
const RefSOL = 0.05

// Quote is a trade's route and price impact.
type Quote struct {
	ImpactPct float64  `json:"impact_pct"`
	Venues    []string `json:"venues"`
	// OutAmount is what the trade gets: tokens (raw) on a buy, SOL on a sell
	OutAmount float64   `json:"out_amount"`
	At        time.Time `json:"at"`
}

// Client asks the quote API, at most one call at a time a second apart,
// and keeps each answer for a minute.
type Client struct {
	HC   *http.Client
	Base string

	mu    sync.Mutex
	last  time.Time
	cache map[string]cached
}

type cached struct {
	q  Quote
	at time.Time
}

// New makes a client.
func New() *Client {
	return &Client{HC: &http.Client{Timeout: 6 * time.Second}, Base: Root, cache: map[string]cached{}}
}

type reply struct {
	InAmount  string `json:"inAmount"`
	OutAmount string `json:"outAmount"`
	RoutePlan []struct {
		SwapInfo struct {
			Label string `json:"label"`
		} `json:"swapInfo"`
	} `json:"routePlan"`
	Error string `json:"error"`
}

// ErrNoRoute is Jupiter finding no route for the trade.
var ErrNoRoute = errors.New("no route")

func (c *Client) quote(ctx context.Context, in, out string, amount uint64) (reply, error) {
	var r reply
	c.mu.Lock()
	wait := time.Until(c.last.Add(time.Second / 4))
	c.last = time.Now().Add(max(wait, 0))
	c.mu.Unlock()
	if wait > 0 {
		select {
		case <-ctx.Done():
			return r, ctx.Err()
		case <-time.After(wait):
		}
	}
	q := url.Values{"inputMint": {in}, "outputMint": {out}, "amount": {strconv.FormatUint(amount, 10)}, "slippageBps": {"50"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Base+"?"+q.Encode(), nil)
	if err != nil {
		return r, err
	}
	req.Header.Set("User-Agent", clients.UserAgent)
	res, err := c.HC.Do(req)
	if err != nil {
		return r, errors.New("Jupiter did not answer")
	}
	defer res.Body.Close()
	if err := json.NewDecoder(res.Body).Decode(&r); err != nil {
		return r, errors.New("Jupiter's answer could not be read")
	}
	if res.StatusCode == 400 || res.StatusCode == 404 || r.Error != "" {
		return r, ErrNoRoute
	}
	if res.StatusCode != 200 {
		return r, fmt.Errorf("Jupiter answered %d", res.StatusCode)
	}
	return r, nil
}

func amt(s string) float64 { v, _ := strconv.ParseFloat(s, 64); return v }

// Impact quotes a trade of sizeSOL of mint (buy: SOL in; sell: the tokens
// worth sizeSOL in) and its price impact against a RefSOL trade.
func (c *Client) Impact(ctx context.Context, mint string, sell bool, sizeSOL float64) (Quote, error) {
	key := fmt.Sprintf("%s|%v|%.9g", mint, sell, sizeSOL)
	c.mu.Lock()
	if h, found := c.cache[key]; found && time.Since(h.at) < time.Minute {
		c.mu.Unlock()
		return h.q, nil
	}
	c.mu.Unlock()
	lamports := func(sol float64) uint64 { return uint64(math.Round(sol * 1e9)) }
	ref, err := c.quote(ctx, SOL, mint, lamports(RefSOL))
	if err != nil {
		return Quote{}, err
	}
	perSOL := amt(ref.OutAmount) / RefSOL // raw tokens a SOL buys at the reference size
	if perSOL <= 0 {
		return Quote{}, ErrNoRoute
	}
	var r reply
	var impact float64
	if !sell {
		if r, err = c.quote(ctx, SOL, mint, lamports(sizeSOL)); err != nil {
			return Quote{}, err
		}
		impact = 1 - (amt(r.OutAmount)/sizeSOL)/perSOL
	} else {
		refIn := uint64(math.Max(1, math.Round(perSOL*RefSOL)))
		back, err := c.quote(ctx, mint, SOL, refIn)
		if err != nil {
			return Quote{}, err
		}
		in := uint64(math.Max(1, math.Round(perSOL*sizeSOL)))
		if r, err = c.quote(ctx, mint, SOL, in); err != nil {
			return Quote{}, err
		}
		refRate := amt(back.OutAmount) / float64(refIn)
		if refRate <= 0 {
			return Quote{}, ErrNoRoute
		}
		impact = 1 - (amt(r.OutAmount)/float64(in))/refRate
	}
	q := Quote{ImpactPct: math.Max(0, impact*100), OutAmount: amt(r.OutAmount), At: time.Now().UTC()}
	seen := map[string]bool{}
	for _, p := range r.RoutePlan {
		if l := p.SwapInfo.Label; l != "" && !seen[l] {
			seen[l] = true
			q.Venues = append(q.Venues, l)
		}
	}
	c.mu.Lock()
	c.cache[key] = cached{q: q, at: time.Now()}
	if len(c.cache) > 2000 {
		c.cache = map[string]cached{}
	}
	c.mu.Unlock()
	return q, nil
}
