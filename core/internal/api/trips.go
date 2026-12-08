package api

import (
	"context"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/mide-clp/tare/internal/review"
)

// fillOf reads a swap as the review does.
// It takes SOL in or out when the quote is SOL, and the fees and tips from the chain.
// It takes the full cost when the price is checked.
func fillOf(x SwapRow) review.Fill {
	f := review.Fill{Signature: x.Signature, At: x.At, Mint: x.Mint, Side: x.Side, Tokens: x.TokenAmount,
		SOLQuoted: isSOL(x.quoteMint), FeesSOL: float64(x.baseLam+x.prioLam+x.tipLam+x.paidLam) / 1e9}
	if x.Symbol != nil {
		f.Symbol = *x.Symbol
	}
	if x.App != nil {
		f.App = *x.App
	}
	if f.SOLQuoted {
		f.SOL = x.quoteAmt
	}
	if x.priced() {
		c := x.fullSOL()
		f.CostSOL = &c
	} else {
		reason := ""
		if x.LeftOutReason != nil {
			reason = *x.LeftOutReason
		}
		switch {
		case x.Status == "pending":
			f.Why = "waiting"
		case reason == "call_budget":
			f.Why = "later"
		case reason == "early", reason == "too_small":
			f.Why = reason
		default:
			f.Why = "no_compare"
		}
	}
	return f
}

// reviewed is a wallet's review: the buys matched to their
// sales over the dates read, their totals, the splits, where it went and
// the simple rule. The trips API and the share card both read it.
type reviewed struct {
	rg     Range
	trades int
	b      review.Book
	cuts   []review.Cut
	rows   []SwapRow
	born   map[string]time.Time
}

// reviewOf works out a wallet's review over rg (widened back to the dates
// the review read, unless narrow), with the hour split in loc.
func (s *Server) reviewOf(ctx context.Context, wl Wallet, rg Range, narrow bool, loc *time.Location) (reviewed, error) {
	// The review reaches back past the report (up to 180 days):
	// pairing a buy with its sale needs no price. A narrower period
	// asked for (day, week) is kept as asked.
	if !narrow {
		var rf *time.Time
		if err := s.DB.QueryRow(ctx, `select review_from from wallets where id = $1`, wl.ID).Scan(&rf); err == nil && rf != nil && rf.Before(rg.From) {
			rg.From = *rf
		}
	}
	rows, err := s.swapRows(ctx, `where s.wallet_id = $1 and s.block_time between $2 and $3 order by s.block_time, s.id`, wl.ID, rg.From, rg.To)
	if err != nil {
		return reviewed{}, err
	}
	// The simple rule: each buy's price 2 hours later, where the pipeline found one
	rule := map[int64]float64{}
	if rr, err := s.DB.Query(ctx, `select r.swap_id, r.price_sol from rule_prices r join swaps s on s.id = r.swap_id
		where s.wallet_id = $1 and r.status = 'ok'`, wl.ID); err == nil {
		for rr.Next() {
			var id int64
			var v float64
			if rr.Scan(&id, &v) == nil {
				rule[id] = v
			}
		}
		rr.Close()
	}
	// What exit would have suited you: each buy's price over the 24 hours after it
	paths := map[int64]*review.Path{}
	if pr, err := s.DB.Query(ctx, `select x.swap_id, x.start_at, x.step_s, s.block_time, x.ref_sol, x.hi, x.lo, x.cl, x.head_start, x.head_cl
		from exit_paths x join swaps s on s.id = x.swap_id
		where s.wallet_id = $1 and x.status = 'ok' and x.ref_sol > 0`, wl.ID); err == nil {
		for pr.Next() {
			var id int64
			var p review.Path
			var step int
			var hi, lo, cl, head []*float64
			var headStart *time.Time
			if pr.Scan(&id, &p.Start, &step, &p.At, &p.Ref, &hi, &lo, &cl, &headStart, &head) == nil {
				p.Step = time.Duration(step) * time.Second
				if p.Step < time.Hour {
					p.At = time.Time{} // a 5-minute path starts at the buy's minute
				}
				p.Hi, p.Lo, p.Cl = nanOf(hi), nanOf(lo), nanOf(cl)
				if headStart != nil && len(head) > 0 {
					p.HeadStart, p.Head = *headStart, nanOf(head)
				}
				paths[id] = &p
			}
		}
		pr.Close()
	}
	// buys Tare looked up and found no prices for
	noPrices := map[int64]bool{}
	if nr, err := s.DB.Query(ctx, `select x.swap_id from exit_paths x join swaps s on s.id = x.swap_id
		where s.wallet_id = $1 and (x.status = 'no_price' or (x.status = 'ok' and coalesce(x.ref_sol, 0) <= 0))`, wl.ID); err == nil {
		for nr.Next() {
			var id int64
			if nr.Scan(&id) == nil {
				noPrices[id] = true
			}
		}
		nr.Close()
	}
	// By token age: each token's first known pool
	born := map[string]time.Time{}
	if br, err := s.mkt(wl).Query(ctx, `select tp.mint, min(p.created_at) from token_pools tp join pools p on p.address = tp.pool_address
		where p.created_at is not null and tp.mint in (select distinct mint from swaps where wallet_id = $1) group by tp.mint
		union all
		select p.base_mint, min(p.created_at) from pools p where p.created_at is not null and p.base_mint in (select distinct mint from swaps where wallet_id = $1) group by p.base_mint`, wl.ID); err == nil {
		for br.Next() {
			var m string
			var at time.Time
			if br.Scan(&m, &at) == nil {
				if old, ok := born[m]; !ok || at.Before(old) {
					born[m] = at
				}
			}
		}
		br.Close()
	}
	fills := make([]review.Fill, 0, len(rows))
	solUSD := 0.0
	for _, x := range rows {
		f := fillOf(x)
		if v, ok := rule[x.ID]; ok && x.Side == "buy" {
			f.RulePrice = &v
		}
		if p, ok := paths[x.ID]; ok && x.Side == "buy" {
			f.Path = p
		}
		f.NoPrices = noPrices[x.ID]
		if at, ok := born[x.Mint]; ok {
			f.TokenBorn = &at
		}
		fills = append(fills, f)
		if p := x.solPrice(); p > 0 {
			solUSD = p
		}
	}
	b := review.Build(fills)
	// open trades at the latest price Tare holds for the token (USD per token)
	if len(b.Open) > 0 && solUSD > 0 {
		marks := map[string]float64{}
		if mr, err := s.DB.Query(ctx, `select mint, mark_usd from positions where wallet_id = $1 and mark_usd is not null`, wl.ID); err == nil {
			for mr.Next() {
				var m string
				var v float64
				if mr.Scan(&m, &v) == nil {
					marks[m] = v
				}
			}
			mr.Close()
		}
		for i, o := range b.Open {
			if v, ok := marks[o.Mint]; ok {
				sol := v * o.Tokens / solUSD
				b.Open[i].ValueSOL = &sol
			}
		}
	}
	if b.Closed == nil {
		b.Closed = []review.Trip{}
	}
	if b.Open == nil {
		b.Open = []review.Open{}
	}
	if b.Unknown == nil {
		b.Unknown = []review.Unknown{}
	}
	cuts := []review.Cut{review.ByHold(b.Closed), review.BySize(b.Closed), review.ByHour(b.Closed, loc), review.ByAge(b.Closed), review.ByApp(b.Closed)}
	return reviewed{rg: rg, trades: len(rows), b: b, cuts: cuts, rows: rows, born: born}, nil
}

// trips is GET /api/wallets/{id}/trips (round trips).
// A token bought from zero and sold back to zero is one closed trade.
// Each closed trade has its result after costs, hold time, size and start hour.
// Tokens still held are separate, at the latest price when there is one.
// Tokens that Tare cannot follow are listed with the reason.
func (s *Server) trips(w http.ResponseWriter, r *http.Request) {
	wl, good := s.walletFor(w, r)
	if !good {
		return
	}
	// The cuts. The hour cut is in the reader's time zone: tz is minutes
	// east of UTC (UTC+1 is 60), as the browser knows it.
	tz, _ := strconv.Atoi(r.URL.Query().Get("tz"))
	if tz < -14*60 || tz > 14*60 {
		tz = 0
	}
	loc := time.FixedZone("", tz*60)
	q := r.URL.Query()
	v, err := s.reviewOf(r.Context(), wl, rangeOf(r, wl), q.Get("from") != "" || q.Get("day") != "", loc)
	if err != nil {
		s.dbFail(w, err)
		return
	}
	rg, b, cuts := v.rg, v.b, v.cuts
	// Each app's fee against Jupiter's published rate; the review still answers without it
	// over What it cost's own dates and trades, so the two pages give the same counts
	crg := rangeOf(r, wl)
	var inCost []SwapRow
	for _, x := range v.rows {
		if !x.At.Before(crg.From) && !x.At.After(crg.To) {
			inCost = append(inCost, x)
		}
	}
	ac, err := s.appCompare(r.Context(), wl.ID, inCost, v.born)
	ac.Range = crg
	if err != nil {
		ac = AppCompare{Apps: []AppUse{}}
	}
	// What exit would have suited you: the buys opened in the period picked,
	// and any of them still without a price path asked for in the background
	var inPeriod []review.Trip
	for _, t := range b.Closed {
		if !t.Opened.Before(crg.From) && !t.Opened.After(crg.To) {
			inPeriod = append(inPeriod, t)
		}
	}
	er := review.ExitsOf(inPeriod)
	if er.Waiting > 0 {
		s.fillExits(wl.ID)
	}
	ok(w, map[string]any{"exit_report": er, "range": s.shownRange(r.Context(), r, wl, rg), "trades": v.trades, "figures": s.figuresOf(r.Context(), wl, crg), "totals": b.Sum(), "closed": b.Closed, "open": b.Open, "unknown": b.Unknown,
		"cuts": cuts, "min_trades": review.MinTrades, "tz_min": tz, "where": review.WhereItWent(cuts, 3),
		"rule": review.AgainstRule(b.Closed), "rule_hold_h": 2, "money": review.MoneyOf(b.Closed), "apps": ac,
		"note": "Each buy is matched to its sales, first in first out; a buy sold in full is in closed. result_sol is after slippage, fees and tips (SOL out less SOL in less fees and tips). cost_sol is missing when a trade in it could not be checked; such trades count in the result, not in the cost. Tokens sold with no buy in these dates, sold past what was bought, or traded against another token are left out (unknown)."})
}

// nanOf reads a price path's steps, NaN for a step with no trade.
func nanOf(v []*float64) []float64 {
	out := make([]float64, len(v))
	for i, x := range v {
		if x == nil {
			out[i] = math.NaN()
		} else {
			out[i] = *x
		}
	}
	return out
}

// fillExits asks, in the background and at most every 10 minutes a wallet,
// for the price paths of the wallet's sold buys that have none yet.
func (s *Server) fillExits(id int64) {
	if s.Engine == nil {
		return
	}
	now := time.Now()
	if v, seen := s.exitsAt.Load(id); seen && now.Sub(v.(time.Time)) < 10*time.Minute {
		return
	}
	s.exitsAt.Store(id, now)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		if err := s.Engine.ExitPaths(ctx, id); err != nil {
			s.logf("exit paths for wallet %d: %v", id, err)
		}
	}()
}

// retrySOL sends a ready report's trades left out for want of SOL's dollar
// price back to pricing once that price is stored, at most every 10 minutes.
func (s *Server) retrySOL(id int64) {
	if s.Engine == nil {
		return
	}
	now := time.Now()
	if v, seen := s.solRetryAt.Load(id); seen && now.Sub(v.(time.Time)) < 10*time.Minute {
		return
	}
	s.solRetryAt.Store(id, now)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if n, err := s.Engine.RetrySOLPrice(ctx, id); err != nil {
			s.logf("wallet %d: trades without SOL's price: %v", id, err)
		} else if n > 0 {
			s.logf("wallet %d: %d trades left out for want of SOL's price go back to pricing", id, n)
		}
	}()
}
