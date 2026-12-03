package pipeline

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/mide-clp/tare/internal/benchmark"
	"github.com/mide-clp/tare/internal/planner"
)

// PlanPages bounds the CoinGecko pages one plan reads (300 trades each,
// newest first): a busy pool fills 24 hours with far more.
const PlanPages = 5

// PlanWindow is how far back a plan looks.
const PlanWindow = 24 * time.Hour

// PlanTTL is how long a pool's recent trades are reused across plans.
const PlanTTL = 10 * time.Minute

// ErrNoSOLPool is returned when the token has no pool paired with SOL.
var ErrNoSOLPool = errors.New("no SOL pool for this token on CoinGecko")

// ErrPlanNeedsLive is returned when the engine replays recorded data.
var ErrPlanNeedsLive = errors.New("the planner needs live data")

// PlanData is one pool's recent trades for the planner.
type PlanData struct {
	Pool    string
	Trades  []planner.Trade
	From    time.Time
	To      time.Time
	Pages   int
	Partial bool // the page bound was reached before PlanWindow was covered
	// Recorded is true when the trades come from a replay set, as of its date
	Recorded bool
}

// planTrade is one pool trade seen from mint, sized in SOL.
func planTrade(mint, from, to string, fromAmt, toAmt float64, at time.Time) (planner.Trade, bool) {
	pt := planner.Trade{At: at}
	switch {
	case to == mint && isSOL(from) && toAmt > 0:
		pt.Side, pt.SizeSOL, pt.Price = benchmark.Buy, fromAmt, fromAmt/toAmt
	case from == mint && isSOL(to) && fromAmt > 0:
		pt.Side, pt.SizeSOL, pt.Price = benchmark.Sell, toAmt, toAmt/fromAmt
	default:
		return pt, false
	}
	return pt, true
}

type planCache struct {
	mu sync.Mutex
	m  map[string]planEntry
}

type planEntry struct {
	d  PlanData
	at time.Time
}

// PlanTrades reads the recent trades of mint's first SOL pool.
func (e *Engine) PlanTrades(ctx context.Context, mint string) (PlanData, error) {
	pools, err := e.TokenPools(ctx, mint)
	if err != nil {
		if e.CG.Replaying() {
			return PlanData{}, ErrPlanNeedsLive
		}
		return PlanData{}, err
	}
	pool := ""
	for _, p := range pools {
		if (p.BaseMint == mint && isSOL(p.QuoteMint)) || (p.QuoteMint == mint && isSOL(p.BaseMint)) {
			pool = p.Address
			break
		}
	}
	if pool == "" {
		return PlanData{}, ErrNoSOLPool
	}
	now := e.Cfg.Now()
	e.plans.mu.Lock()
	if c, ok := e.plans.m[pool]; ok && now.Sub(c.at) < PlanTTL {
		e.plans.mu.Unlock()
		return c.d, nil
	}
	e.plans.mu.Unlock()

	d := PlanData{Pool: pool, From: now.Add(-PlanWindow), To: now}
	if e.CG.Replaying() {
		// recorded data: the recording holds a pool's trades around the
		// wallet's own swaps, so the latest 24 hours of them it has
		var last *time.Time
		if err := e.DB.QueryRow(ctx, `select max(block_time) from cg_trades where pool_address = $1`, pool).Scan(&last); err != nil {
			return PlanData{}, err
		}
		if last == nil {
			return PlanData{}, ErrPlanNeedsLive
		}
		d.To = last.Add(time.Second)
		d.From = d.To.Add(-PlanWindow)
		ts, err := e.loadTrades(ctx, pool, d.From, d.To)
		if err != nil {
			return PlanData{}, err
		}
		d.Recorded = true
		for _, t := range ts {
			if pt, ok := planTrade(mint, t.From, t.To, t.FromAmt, t.ToAmt, t.At); ok && !t.Anomalous {
				d.Trades = append(d.Trades, pt)
			}
		}
		return d, nil
	}
	cursor := ""
	for d.Pages < PlanPages {
		pg, err := e.CG.TradesRange(ctx, pool, d.From, d.To, cursor)
		if err != nil {
			return PlanData{}, err
		}
		d.Pages++
		for _, t := range pg.Trades {
			if pt, ok := planTrade(mint, t.FromToken, t.ToToken, t.FromAmount, t.ToAmount, t.BlockTime); ok && !t.Anomalous {
				d.Trades = append(d.Trades, pt)
			}
		}
		if pg.Next == "" {
			break
		}
		cursor = pg.Next
		if d.Pages == PlanPages {
			d.Partial = true
		}
	}
	e.plans.mu.Lock()
	if e.plans.m == nil {
		e.plans.m = map[string]planEntry{}
	}
	for k, v := range e.plans.m {
		if now.Sub(v.at) >= PlanTTL {
			delete(e.plans.m, k)
		}
	}
	e.plans.m[pool] = planEntry{d: d, at: now}
	e.plans.mu.Unlock()
	return d, nil
}
