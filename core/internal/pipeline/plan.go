package pipeline

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/mide-clp/tare/internal/benchmark"
	"github.com/mide-clp/tare/internal/planner"
	"github.com/mide-clp/tare/internal/solana/decode"
	"github.com/mide-clp/tare/internal/swaps"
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
	var sol []string
	for _, p := range pools {
		if (p.BaseMint == mint && isSOL(p.QuoteMint)) || (p.QuoteMint == mint && isSOL(p.BaseMint)) {
			sol = append(sol, p.Address)
		}
	}
	if len(sol) == 0 {
		return PlanData{}, ErrNoSOLPool
	}
	// live: CoinGecko's first SOL pool, its deepest
	pool := sol[0]
	if e.CG.Replaying() {
		// recorded data holds a pool's trades only around the wallet's own
		// swaps, so the first SOL pool may have a handful while another has
		// hundreds: plan from the SOL pool with the most trades in its latest
		// 24 hours
		var best string
		if err := e.DB.QueryRow(ctx, `select p from unnest($1::text[]) with ordinality as u(p, i)
			cross join lateral (select count(*) n from cg_trades c, (select max(block_time) m from cg_trades where pool_address = u.p) l
				where c.pool_address = u.p and c.block_time > l.m - $2::interval) k
			order by k.n desc, u.i limit 1`, sol, fmt.Sprintf("%d seconds", int(PlanWindow.Seconds()))).Scan(&best); err != nil {
			return PlanData{}, err
		}
		pool = best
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

// PlanHint is what Tare knows about planning a token without calling
// CoinGecko: the recent trades when they are at hand (recorded data, or a
// plan read in the last PlanTTL), else whether a SOL pool is known and its
// 24-hour volume as CoinGecko last gave it.
type PlanHint struct {
	Data         *PlanData
	SOLPool      bool
	Volume24hUSD float64
}

// PlanKnown answers PlanHint for mint from the database and the plan cache.
func (e *Engine) PlanKnown(ctx context.Context, mint string) (PlanHint, error) {
	if e.CG.Replaying() {
		d, err := e.PlanTrades(ctx, mint)
		switch {
		case errors.Is(err, ErrNoSOLPool), errors.Is(err, ErrPlanNeedsLive):
			return PlanHint{}, nil
		case err != nil:
			return PlanHint{}, err
		}
		return PlanHint{Data: &d, SOLPool: true}, nil
	}
	var pool string
	var vol *float64
	err := e.DB.QueryRow(ctx, `select p.address, p.volume_24h_usd from token_pools tp join pools p on p.address = tp.pool_address
		where tp.mint = $1 and ((p.base_mint = $1 and p.quote_mint = any($2)) or (p.quote_mint = $1 and p.base_mint = any($2)))
		order by tp.rank limit 1`, mint, solMints()).Scan(&pool, &vol)
	if errors.Is(err, pgx.ErrNoRows) {
		return PlanHint{}, nil
	}
	if err != nil {
		return PlanHint{}, err
	}
	h := PlanHint{SOLPool: true}
	if vol != nil {
		h.Volume24hUSD = *vol
	}
	e.plans.mu.Lock()
	if c, ok := e.plans.m[pool]; ok && e.Cfg.Now().Sub(c.at) < PlanTTL {
		d := c.d
		h.Data = &d
	}
	e.plans.mu.Unlock()
	return h, nil
}

func solMints() []string { return []string{swaps.WSOL, decode.Token2022NativeMint} }
