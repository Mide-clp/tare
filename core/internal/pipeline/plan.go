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
	if e.CG.Replaying() {
		return PlanData{}, ErrPlanNeedsLive
	}
	pools, err := e.TokenPools(ctx, mint)
	if err != nil {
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
	cursor := ""
	for d.Pages < PlanPages {
		pg, err := e.CG.TradesRange(ctx, pool, d.From, d.To, cursor)
		if err != nil {
			return PlanData{}, err
		}
		d.Pages++
		for _, t := range pg.Trades {
			pt := planner.Trade{At: t.BlockTime}
			switch {
			case t.ToToken == mint && isSOL(t.FromToken) && t.ToAmount > 0:
				pt.Side, pt.SizeSOL, pt.Price = benchmark.Buy, t.FromAmount, t.FromAmount/t.ToAmount
			case t.FromToken == mint && isSOL(t.ToToken) && t.FromAmount > 0:
				pt.Side, pt.SizeSOL, pt.Price = benchmark.Sell, t.ToAmount, t.ToAmount/t.FromAmount
			default:
				continue
			}
			if t.Anomalous {
				continue
			}
			d.Trades = append(d.Trades, pt)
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
