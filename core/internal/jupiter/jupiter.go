// Package jupiter gets the route and the price impact of a trade size from Jupiter's free quote API.
// It only gets quotes. It sends no trade.
//
// The package measures the price impact. Jupiter's own field rounds small trades to 0.
// The impact compares the rate of the size with the rate of a small reference trade.
// The reference trade uses the same route at the same moment.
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
	// Pools are the addresses of the pools the trade goes through
	Pools []string `json:"pools,omitempty"`
	// OutAmount is what the trade gets: tokens (raw) on a buy, SOL on a sell
	OutAmount float64   `json:"out_amount"`
	At        time.Time `json:"at"`
}

// Client asks the quote API, at most one call at a time a second apart,
// and keeps each answer for a minute.
type Client struct {
	HC   *http.Client
	Base string
	// PriceBase is the price API ("": no prices asked).
	PriceBase string

	mu   sync.Mutex
	last time.Time
	// lastPrice paces price calls, one a second
	lastPrice time.Time
	cache     map[string]cached
	refCache  map[string]refs
	largest   map[string]Largest
}

type cached struct {
	q  Quote
	at time.Time
}

// New makes a client.
func New() *Client {
	return &Client{HC: &http.Client{Timeout: 6 * time.Second}, Base: Root, PriceBase: PriceRoot, cache: map[string]cached{}}
}

type reply struct {
	InAmount  string `json:"inAmount"`
	OutAmount string `json:"outAmount"`
	RoutePlan []struct {
		SwapInfo struct {
			Label  string `json:"label"`
			AmmKey string `json:"ammKey"`
		} `json:"swapInfo"`
	} `json:"routePlan"`
	Error string `json:"error"`
}

// ErrNoRoute is Jupiter finding no route for the trade.
var ErrNoRoute = errors.New("no route")

// turn waits for this client's next turn to call Jupiter.
func (c *Client) turn(ctx context.Context) error {
	c.mu.Lock()
	wait := time.Until(c.last.Add(time.Second / 4))
	c.last = time.Now().Add(max(wait, 0))
	c.mu.Unlock()
	if wait > 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
	return nil
}

func (c *Client) quote(ctx context.Context, in, out string, amount uint64) (reply, error) {
	var r reply
	if err := c.turn(ctx); err != nil {
		return r, err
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

func lamports(sol float64) uint64 { return uint64(math.Round(sol * 1e9)) }

// refs are the reference rates for mint at RefSOL: raw tokens a SOL buys,
// and (for a sell) SOL a raw token brings back. One minute old at most.
type refs struct {
	perSOL  float64
	refRate float64
	at      time.Time
}

func (c *Client) refs(ctx context.Context, mint string, sell bool) (refs, error) {
	key := fmt.Sprintf("ref|%s|%v", mint, sell)
	c.mu.Lock()
	if h, found := c.refCache[key]; found && time.Since(h.at) < time.Minute {
		c.mu.Unlock()
		return h, nil
	}
	c.mu.Unlock()
	ref, err := c.quote(ctx, SOL, mint, lamports(RefSOL))
	if err != nil {
		return refs{}, err
	}
	r := refs{perSOL: amt(ref.OutAmount) / RefSOL, at: time.Now()}
	if r.perSOL <= 0 {
		return refs{}, ErrNoRoute
	}
	if sell {
		refIn := uint64(math.Max(1, math.Round(r.perSOL*RefSOL)))
		back, err := c.quote(ctx, mint, SOL, refIn)
		if err != nil {
			return refs{}, err
		}
		if r.refRate = amt(back.OutAmount) / float64(refIn); r.refRate <= 0 {
			return refs{}, ErrNoRoute
		}
	}
	c.mu.Lock()
	if c.refCache == nil || len(c.refCache) > 500 {
		c.refCache = map[string]refs{}
	}
	c.refCache[key] = r
	c.mu.Unlock()
	return r, nil
}

// at quotes sizeSOL against the reference rates: one quote.
func (c *Client) at(ctx context.Context, mint string, sell bool, rf refs, sizeSOL float64) (Quote, error) {
	var r reply
	var err error
	var impact float64
	if !sell {
		if r, err = c.quote(ctx, SOL, mint, lamports(sizeSOL)); err != nil {
			return Quote{}, err
		}
		impact = 1 - (amt(r.OutAmount)/sizeSOL)/rf.perSOL
	} else {
		in := uint64(math.Max(1, math.Round(rf.perSOL*sizeSOL)))
		if r, err = c.quote(ctx, mint, SOL, in); err != nil {
			return Quote{}, err
		}
		impact = 1 - (amt(r.OutAmount)/float64(in))/rf.refRate
	}
	q := Quote{ImpactPct: math.Max(0, impact*100), OutAmount: amt(r.OutAmount), At: time.Now().UTC()}
	seen := map[string]bool{}
	for _, p := range r.RoutePlan {
		if l := p.SwapInfo.Label; l != "" && !seen[l] {
			seen[l] = true
			q.Venues = append(q.Venues, l)
		}
		if k := p.SwapInfo.AmmKey; k != "" {
			q.Pools = append(q.Pools, k)
		}
	}
	return q, nil
}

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
	rf, err := c.refs(ctx, mint, sell)
	if err != nil {
		return Quote{}, err
	}
	q, err := c.at(ctx, mint, sell, rf, sizeSOL)
	if err != nil {
		return Quote{}, err
	}
	c.keep(key, q)
	return q, nil
}

func (c *Client) keep(key string, q Quote) {
	c.mu.Lock()
	if c.cache == nil || len(c.cache) > 2000 {
		c.cache = map[string]cached{}
	}
	c.cache[key] = cached{q: q, at: time.Now()}
	c.mu.Unlock()
}

// MaxSearch is the most quotes one search for the largest sizes asks for.
const MaxSearch = 6

// SearchTTL is how long the largest sizes for a token and side are kept.
const SearchTTL = 5 * time.Minute

// Largest is the largest trade Jupiter prices under 1% and under 5% price
// impact, found from at most MaxSearch quotes and kept for SearchTTL.
// Under1 or Under5 is 0 when even the smallest size asked was over; Below
// is then that size.
type Largest struct {
	Under1 float64 `json:"under_1pct_sol"`
	Under5 float64 `json:"under_5pct_sol"`
	Below1 float64 `json:"below_1pct_sol,omitempty"`
	Below5 float64 `json:"below_5pct_sol,omitempty"`
	// More1 and More5 are true when no size asked reached the target: the
	// largest is more than Under1 or Under5, not about it
	More1  bool      `json:"more_1pct,omitempty"`
	More5  bool      `json:"more_5pct,omitempty"`
	Quotes int       `json:"quotes"`
	At     time.Time `json:"at"`
}

// point is one quoted size and its price impact (percent).
type point struct{ x, p float64 }

// MinSearchSOL and MaxSearchSOL bound the sizes a search asks about.
const (
	MinSearchSOL = 0.01
	MaxSearchSOL = 100000
)

// Largest searches for the largest sizes under 1% and 5%. seed is a size
// already quoted (its impact in percent), so the search starts near it.
// Each target gets up to half the quotes (next says where to ask). It stops
// once a size lands within 30% under the target.
func (c *Client) Largest(ctx context.Context, mint string, sell bool, seedSOL, seedPct float64) (Largest, error) {
	key := fmt.Sprintf("%s|%v", mint, sell)
	c.mu.Lock()
	if h, found := c.largest[key]; found && time.Since(h.At) < SearchTTL {
		c.mu.Unlock()
		return h, nil
	}
	c.mu.Unlock()
	rf, err := c.refs(ctx, mint, sell)
	if err != nil {
		return Largest{}, err
	}
	pts := []point{}
	if seedSOL > 0 {
		pts = append(pts, point{seedSOL, seedPct})
	}
	out := Largest{}
	ask := func(x float64) error {
		q, err := c.at(ctx, mint, sell, rf, x)
		out.Quotes++
		switch {
		case errors.Is(err, ErrNoRoute):
			pts = append(pts, point{x, 100}) // too big to route at all
		case err != nil:
			return err
		default:
			pts = append(pts, point{x, q.ImpactPct})
		}
		return nil
	}
	for i, t := range []float64{5, 1} {
		budget := MaxSearch / 2
		if i == 1 {
			budget = MaxSearch - out.Quotes
		}
		for n := 0; n < budget; n++ {
			lo, hi := bracket(pts, t)
			if lo != nil && lo.p >= 0.7*t {
				break
			}
			x := next(pts, lo, hi, t)
			if x <= 0 {
				break
			}
			if err := ask(x); err != nil {
				return Largest{}, err
			}
		}
		lo, hi := bracket(pts, t)
		v, below := 0.0, 0.0
		if lo != nil {
			v = lo.x
		} else if hi != nil {
			below = hi.x
		}
		more := hi == nil && lo != nil && lo.p < 0.7*t
		if t == 5 {
			out.Under5, out.Below5, out.More5 = v, below, more
		} else {
			out.Under1, out.Below1, out.More1 = v, below, more
		}
	}
	out.At = time.Now().UTC()
	c.mu.Lock()
	if c.largest == nil || len(c.largest) > 500 {
		c.largest = map[string]Largest{}
	}
	c.largest[key] = out
	c.mu.Unlock()
	return out, nil
}

// bracket is the largest size under t and the smallest at or over it.
func bracket(pts []point, t float64) (lo, hi *point) {
	for i := range pts {
		p := &pts[i]
		if p.p < t && (lo == nil || p.x > lo.x) {
			lo = p
		}
		if p.p >= t && (hi == nil || p.x < hi.x) {
			hi = p
		}
	}
	return lo, hi
}

// next is the size to ask about for target t (percent), 0 when none is left.
// It aims at 90% of t, where a pool with even money (x times y constant)
// through the nearest point under t (else over it) would be; between two
// sizes it stays strictly inside them.
func next(pts []point, lo, hi *point, t float64) float64 {
	if len(pts) == 0 {
		return 1
	}
	if lo != nil && hi != nil && hi.x/lo.x < 1.15 {
		return 0
	}
	near := lo
	if near == nil {
		near = hi
	}
	aim := 0.9 * t / 100
	var x float64
	// x times y constant: impact p (fraction) at size x means a SOL side
	// of x(1-p)/p, which reaches aim at side * aim/(1-aim)
	if p := math.Min(near.p, 99) / 100; p <= 0.0001 {
		x = near.x * 20
	} else {
		x = near.x * (1 - p) / p * aim / (1 - aim)
	}
	x = math.Min(math.Max(x, near.x/200), near.x*200)
	if lo != nil {
		x = math.Max(x, lo.x*1.1)
	}
	if hi != nil {
		x = math.Min(x, hi.x/1.1)
	}
	if lo != nil && hi != nil && (x <= lo.x || x >= hi.x) {
		x = math.Sqrt(lo.x * hi.x)
	}
	x = math.Min(math.Max(x, MinSearchSOL), MaxSearchSOL)
	for _, p := range pts {
		if math.Abs(p.x-x) < 1e-9 {
			return 0
		}
	}
	return x
}

// SellValue is what selling amount (raw units) of mint for SOL would get
// now, in SOL, by Jupiter's quote across all pools: ErrNoRoute when it
// finds none.
func (c *Client) SellValue(ctx context.Context, mint string, amount uint64) (float64, error) {
	if amount == 0 {
		return 0, nil
	}
	r, err := c.quote(ctx, mint, SOL, amount)
	if err != nil {
		return 0, err
	}
	return amt(r.OutAmount) / 1e9, nil
}

// PriceRoot is Jupiter's price API.
const PriceRoot = "https://lite-api.jup.ag/price/v3"

// Price is mint's dollar price by Jupiter's price API: ErrNoRoute when it
// has none. A price is not a value: a holding is worth no more than its
// pools could pay for it.
func (c *Client) Price(ctx context.Context, mint string) (float64, error) {
	if c.PriceBase == "" {
		return 0, ErrNoRoute
	}
	// a refusal for asking too often waits a moment and asks again, twice
	// at most, so the holding is valued in this pass, not the next
	for try := 0; ; try++ {
		p, err := c.price(ctx, mint)
		if !errors.Is(err, errBusy) || try == 2 {
			return p, err
		}
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-time.After(PriceBackoff << try):
		}
	}
}

// PriceGap is the least time between two price calls; PriceBackoff the
// first wait after a refusal for asking too often (then twice as long).
var (
	PriceGap     = time.Second
	PriceBackoff = 2 * time.Second
)

var errBusy = errors.New("Jupiter answered 429")

func (c *Client) price(ctx context.Context, mint string) (float64, error) {
	c.mu.Lock()
	wait := time.Until(c.lastPrice.Add(PriceGap))
	c.lastPrice = time.Now().Add(max(wait, 0))
	c.mu.Unlock()
	if wait > 0 {
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-time.After(wait):
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.PriceBase+"?"+url.Values{"ids": {mint}}.Encode(), nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("User-Agent", clients.UserAgent)
	res, err := c.HC.Do(req)
	if err != nil {
		return 0, errors.New("Jupiter did not answer")
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusTooManyRequests {
		return 0, errBusy
	}
	if res.StatusCode != 200 {
		return 0, fmt.Errorf("Jupiter answered %d", res.StatusCode)
	}
	var out map[string]*struct {
		USDPrice float64 `json:"usdPrice"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return 0, errors.New("Jupiter's answer could not be read")
	}
	if p := out[mint]; p != nil && p.USDPrice > 0 {
		return p.USDPrice, nil
	}
	return 0, ErrNoRoute
}
